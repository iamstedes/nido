set -e; l=$1   # en, it: the first video; owls: the second
if [ "$l" = owls ]; then n=982; a=audio-owls; g=${GAIN:--3}; o=nido-owls; else n=1440; a=audio; g=-1.2; o=nido-promo-$l; fi
[ -n "$2" ] || node render.mjs $l full   # any second argument: keep the frames already rendered
ffmpeg -v error -y -framerate 60 -i out/f-$l/%05d.jpg -i out/$a.wav -af "volume=${g}dB,alimiter=limit=0.84:level=false,aresample=48000" -vf "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p" -c:v libx264 -preset medium -crf 17 -colorspace bt709 -color_primaries bt709 -color_trc bt709 -c:a aac -b:a 256k -movflags +faststart -frames:v $n -t $(python3 -c "print($n/60)") out/$o.mp4
ffprobe -v error -show_entries stream=codec_name,width,height,r_frame_rate,nb_frames,duration -of compact out/$o.mp4; ls -la out/$o.mp4
ffmpeg -hide_banner -nostats -i out/$o.mp4 -af ebur128=peak=true -f null - 2>&1 | tail -12 | grep -E "I:|Peak:"
