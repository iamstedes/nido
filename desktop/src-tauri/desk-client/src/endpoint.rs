//! Where the daemon listens and how to reach it.

use std::fmt;
use std::io;
use std::path::PathBuf;
use std::pin::Pin;

use tokio::io::{AsyncRead, AsyncWrite};

/// The daemon: its unix socket (the normal way, on every OS), or a loopback
/// HTTP listener (development, and the fallback if a socket can't be used).
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Endpoint {
    Unix(PathBuf),
    /// host:port of an `http://` URL. Only loopback hosts are accepted.
    Http {
        host: String,
        port: u16,
    },
}

pub(crate) trait Io: AsyncRead + AsyncWrite + Send + Unpin {}
impl<T: AsyncRead + AsyncWrite + Send + Unpin> Io for T {}

pub(crate) type Conn = Pin<Box<dyn Io>>;

impl Endpoint {
    /// Parses "unix:/path", "http://127.0.0.1:7351" or a bare socket path.
    pub fn parse(s: &str) -> Result<Endpoint, String> {
        if let Some(rest) = s.strip_prefix("http://") {
            let hostport = rest.split('/').next().unwrap_or_default();
            let (host, port) = hostport
                .rsplit_once(':')
                .ok_or_else(|| format!("{s}: missing port"))?;
            let port: u16 = port.parse().map_err(|_| format!("{s}: bad port"))?;
            let host = host
                .trim_start_matches('[')
                .trim_end_matches(']')
                .to_string();
            if !(host == "localhost"
                || host
                    .parse::<std::net::IpAddr>()
                    .map(|ip| ip.is_loopback())
                    .unwrap_or(false))
            {
                // docs/protocol.md: nothing on the network without TLS. /desk/v1 is local only.
                return Err(format!(
                    "{s}: only loopback addresses (127.0.0.1, ::1, localhost)"
                ));
            }
            return Ok(Endpoint::Http { host, port });
        }
        if s.starts_with("https://") {
            return Err(format!(
                "{s}: the daemon serves /desk/v1 on its socket or loopback HTTP only"
            ));
        }
        let path = s.strip_prefix("unix:").unwrap_or(s);
        if path.is_empty() {
            return Err("empty socket path".into());
        }
        Ok(Endpoint::Unix(PathBuf::from(path)))
    }

    /// The Host header to send.
    pub(crate) fn authority(&self) -> String {
        match self {
            Endpoint::Unix(_) => "localhost".into(),
            Endpoint::Http { host, port } if host.contains(':') => format!("[{host}]:{port}"),
            Endpoint::Http { host, port } => format!("{host}:{port}"),
        }
    }

    pub(crate) async fn connect(&self) -> io::Result<Conn> {
        match self {
            Endpoint::Http { host, port } => {
                let s = tokio::net::TcpStream::connect((host.as_str(), *port)).await?;
                s.set_nodelay(true)?;
                Ok(Box::pin(s))
            }
            Endpoint::Unix(path) => connect_unix(path.clone()).await,
        }
    }
}

impl fmt::Display for Endpoint {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Endpoint::Unix(p) => write!(f, "unix:{}", p.display()),
            Endpoint::Http { .. } => write!(f, "http://{}", self.authority()),
        }
    }
}

#[cfg(unix)]
async fn connect_unix(path: PathBuf) -> io::Result<Conn> {
    use tokio::net::UnixStream;
    let stream = UnixStream::connect(path).await?;
    // Our own uid, without unsafe code: that of a socket pair we just made.
    let own = UnixStream::pair()?.0.peer_cred()?.uid();
    check_owner(stream.peer_cred()?.uid(), own)?;
    Ok(Box::pin(stream))
}

/// Only a daemon of this user: a socket in the temp folder sits where other
/// users can write too, and what answers there gets the person's messages.
#[cfg(unix)]
fn check_owner(peer: u32, own: u32) -> io::Result<()> {
    if peer == own {
        return Ok(());
    }
    Err(io::Error::new(
        io::ErrorKind::PermissionDenied,
        "the socket belongs to another user",
    ))
}

/// Windows: AF_UNIX through uds_windows (blocking connect, then non-blocking
/// I/O polled by async-io's reactor), bridged to tokio's traits. Not yet run
/// on a real Windows machine: see desktop/README.md.
#[cfg(windows)]
async fn connect_unix(path: PathBuf) -> io::Result<Conn> {
    use tokio_util::compat::FuturesAsyncReadCompatExt;
    let s = tokio::task::spawn_blocking(move || uds_windows::UnixStream::connect(path))
        .await
        .map_err(io::Error::other)??;
    let s = async_io::Async::new(win::Stream(s))?;
    Ok(Box::pin(s.compat()))
}

#[cfg(windows)]
mod win {
    use std::io::{self, Read, Write};
    use std::os::windows::io::{AsSocket, BorrowedSocket};

    /// uds_windows' stream, marked safe for async-io: its Read and Write
    /// never close or replace the socket.
    pub struct Stream(pub uds_windows::UnixStream);

    impl Read for Stream {
        fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
            self.0.read(buf)
        }
    }
    impl Write for Stream {
        fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
            self.0.write(buf)
        }
        fn flush(&mut self) -> io::Result<()> {
            self.0.flush()
        }
    }
    impl AsSocket for Stream {
        fn as_socket(&self) -> BorrowedSocket<'_> {
            self.0.as_socket()
        }
    }
    // SAFETY: the wrapped socket is only dropped with the wrapper.
    unsafe impl async_io::IoSafe for Stream {}
}

#[cfg(not(any(unix, windows)))]
async fn connect_unix(_path: PathBuf) -> io::Result<Conn> {
    Err(io::Error::new(
        io::ErrorKind::Unsupported,
        "no unix sockets on this platform",
    ))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn only_this_users_daemon() {
        assert!(check_owner(1000, 1000).is_ok());
        let refused = check_owner(1001, 1000).unwrap_err();
        assert_eq!(refused.kind(), io::ErrorKind::PermissionDenied);
    }

    #[test]
    fn parses_endpoints() {
        assert_eq!(
            Endpoint::parse("unix:/tmp/d.sock").unwrap(),
            Endpoint::Unix("/tmp/d.sock".into())
        );
        assert_eq!(
            Endpoint::parse("/tmp/d.sock").unwrap(),
            Endpoint::Unix("/tmp/d.sock".into())
        );
        assert_eq!(
            Endpoint::parse("http://127.0.0.1:7351").unwrap(),
            Endpoint::Http {
                host: "127.0.0.1".into(),
                port: 7351
            }
        );
        assert_eq!(
            Endpoint::parse("http://[::1]:7351/").unwrap().to_string(),
            "http://[::1]:7351"
        );
        assert!(Endpoint::parse("http://192.0.2.10:7351").is_err());
        assert!(Endpoint::parse("https://127.0.0.1:7351").is_err());
        assert!(Endpoint::parse("http://127.0.0.1").is_err());
        assert!(Endpoint::parse("").is_err());
    }
}
