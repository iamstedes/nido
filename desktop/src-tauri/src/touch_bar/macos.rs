//! The NSTouchBar of the deck's window: public AppKit only. macOS shows it while
//! that window has the focus, and an app has no public way to show one otherwise
//! (docs/touch-bar.md).
//!
//! Two items, built once, of fixed widths that fill the bar. The first cuts its
//! text; the second holds the buttons or the count, so nothing moves when a
//! request arrives and macOS drops neither.
//!
//! While a text field of the page has the focus, WebKit puts its own bar (emoji,
//! suggestions) in place of this one.

use std::cell::RefCell;

use objc2::rc::Retained;
use objc2::runtime::{AnyObject, NSObject};
use objc2::{define_class, msg_send, sel, AnyThread, DefinedClass, MainThreadMarker, MainThreadOnly};
use objc2_app_kit::{
    NSButton, NSColor, NSCustomTouchBarItem, NSFont, NSFontAttributeName, NSFontWeightMedium, NSFontWeightRegular,
    NSFontWeightSemibold, NSForegroundColorAttributeName, NSImage, NSImageView, NSLayoutConstraint, NSLineBreakMode,
    NSTextAlignment, NSTextField, NSTouchBar, NSTouchBarItem, NSTouchBarItemPriorityHigh, NSView, NSWindow,
};
use objc2_foundation::{
    ns_string, NSArray, NSAttributedString, NSData, NSDataBase64DecodingOptions, NSDictionary, NSSet, NSSize, NSString,
};
use serde_json::json;
use tauri::{AppHandle, Emitter};

use super::{rgb, Ask, View};
use crate::{events as ev, window};

const BIRD: NSSize = NSSize { width: 40.0, height: 30.0 };
const BUTTON: f64 = 104.0;
const GAP: f64 = 8.0;
const SIDE: f64 = 2.0 * BUTTON + GAP;
/// An app's part of the bar next to the Control Strip, measured on a 16-inch
/// 2019. The widths are fixed on it: the bar doesn't stretch a view with its own
/// constraints, and one wider than the room pushes the buttons off the edge.
const ROOM: f64 = 685.0;
const ALLOW: isize = 1;
const DENY: isize = 2;

struct Touched {
    app: AppHandle,
    /// The request the buttons are drawn for.
    request: RefCell<Option<String>>,
}

define_class!(
    // SAFETY: NSObject has no subclassing requirements and this type has no Drop.
    #[unsafe(super(NSObject))]
    #[thread_kind = MainThreadOnly]
    #[name = "NidoTouchBarTarget"]
    #[ivars = Touched]
    struct Target;

    impl Target {
        #[unsafe(method(touched:))]
        fn touched(&self, sender: &NSButton) {
            let Some(id) = self.ivars().request.borrow().clone() else { return };
            let decision = match sender.tag() {
                ALLOW => "allow",
                DENY => "deny",
                _ => return,
            };
            if let Err(e) = self.ivars().app.emit(ev::TOUCH_BAR, json!({ "id": id, "decision": decision })) {
                log::warn!("touch bar: {e}");
            }
        }
    }
);

struct Bar {
    bar: Retained<NSTouchBar>,
    target: Retained<Target>,
    bird: Retained<NSImageView>,
    /// The PNG now in `bird`.
    drawn: String,
    name: Retained<NSTextField>,
    line: Retained<NSTextField>,
    allow: Retained<NSButton>,
    deny: Retained<NSButton>,
    count: Retained<NSTextField>,
}

thread_local! {
    /// AppKit's objects stay on the main thread.
    static BAR: RefCell<Option<Bar>> = const { RefCell::new(None) };
}

pub fn show(app: &AppHandle, view: Option<View>) {
    let Some(w) = window::deck(app) else { return };
    let app = app.clone();
    let result = w.with_webview(move |webview| {
        let Some(mtm) = MainThreadMarker::new() else { return };
        // SAFETY: with_webview supplies a live WKWebView (an NSView) on the
        // main thread. The reference stays inside the callback.
        let page = unsafe { &*webview.inner().cast::<NSView>() };
        let Some(ns) = page.window() else { return };
        BAR.with_borrow_mut(|slot| match view {
            None => {
                if slot.take().is_some() {
                    set_bar(&ns, None);
                }
            }
            Some(view) => {
                let new = slot.is_none();
                let bar = slot.get_or_insert_with(|| Bar::new(app, mtm));
                bar.draw(&view);
                if new {
                    set_bar(&ns, Some(&bar.bar));
                }
            }
        });
    });
    if let Err(e) = result {
        log::warn!("touch bar: {e}");
    }
}

fn set_bar(window: &NSWindow, bar: Option<&NSTouchBar>) {
    // SAFETY: NSResponder.touchBar (macOS 10.12.2) takes an NSTouchBar or nil;
    // objc2-app-kit doesn't have the setter.
    unsafe { msg_send![window, setTouchBar: bar] }
}

impl Bar {
    fn new(app: AppHandle, mtm: MainThreadMarker) -> Bar {
        let target = Target::alloc(mtm).set_ivars(Touched { app, request: RefCell::new(None) });
        // SAFETY: NSObject's init.
        let target: Retained<Target> = unsafe { msg_send![super(target), init] };

        let bird = NSImageView::new(mtm);
        // SAFETY: the weights are constants of AppKit.
        let (regular, medium, semibold) = unsafe { (NSFontWeightRegular, NSFontWeightMedium, NSFontWeightSemibold) };
        let name = label(12.0, semibold, mtm);
        let line = label(12.0, regular, mtm);
        let count = label(13.0, medium, mtm);
        count.setAlignment(NSTextAlignment::Right);
        count.setTextColor(Some(&color("#b8b8b8")));
        let allow = button(&target, ALLOW, mtm);
        let deny = button(&target, DENY, mtm);

        let status = holder(&[&bird, &name, &line], mtm);
        let side = holder(&[&allow, &deny, &count], mtm);
        let mut rules = vec![
            status.widthAnchor().constraintEqualToConstant(ROOM - GAP - SIDE),
            status.heightAnchor().constraintEqualToConstant(BIRD.height),
            bird.leadingAnchor().constraintEqualToAnchor(&status.leadingAnchor()),
            bird.topAnchor().constraintEqualToAnchor(&status.topAnchor()),
            bird.widthAnchor().constraintEqualToConstant(BIRD.width),
            bird.heightAnchor().constraintEqualToConstant(BIRD.height),
            name.topAnchor().constraintEqualToAnchor(&status.topAnchor()),
            line.bottomAnchor().constraintEqualToAnchor(&status.bottomAnchor()),
            side.widthAnchor().constraintEqualToConstant(SIDE),
            side.heightAnchor().constraintEqualToConstant(BIRD.height),
            allow.leadingAnchor().constraintEqualToAnchor(&side.leadingAnchor()),
            deny.trailingAnchor().constraintEqualToAnchor(&side.trailingAnchor()),
            count.leadingAnchor().constraintEqualToAnchor(&side.leadingAnchor()),
            count.trailingAnchor().constraintEqualToAnchor(&side.trailingAnchor()),
            count.centerYAnchor().constraintEqualToAnchor(&side.centerYAnchor()),
        ];
        for text in [&name, &line] {
            rules.push(text.leadingAnchor().constraintEqualToAnchor_constant(&bird.trailingAnchor(), GAP));
            rules.push(text.trailingAnchor().constraintEqualToAnchor(&status.trailingAnchor()));
        }
        for b in [&allow, &deny] {
            rules.push(b.widthAnchor().constraintEqualToConstant(BUTTON));
            rules.push(b.topAnchor().constraintEqualToAnchor(&side.topAnchor()));
            rules.push(b.bottomAnchor().constraintEqualToAnchor(&side.bottomAnchor()));
        }
        NSLayoutConstraint::activateConstraints(&NSArray::from_retained_slice(&rules));

        let ids = [ns_string!("dev.nido.touchbar.status"), ns_string!("dev.nido.touchbar.side")];
        let items: Vec<Retained<NSTouchBarItem>> = ids
            .iter()
            .zip([&status, &side])
            .map(|(id, view)| {
                let item = NSCustomTouchBarItem::initWithIdentifier(NSCustomTouchBarItem::alloc(mtm), id);
                item.setView(view);
                item.setVisibilityPriority(NSTouchBarItemPriorityHigh);
                item.into_super()
            })
            .collect();
        let bar = NSTouchBar::init(NSTouchBar::alloc(mtm));
        bar.setTemplateItems(&NSSet::from_retained_slice(&items));
        bar.setDefaultItemIdentifiers(&NSArray::from_slice(&ids));
        Bar { bar, target, bird, drawn: String::new(), name, line, allow, deny, count }
    }

    fn draw(&mut self, v: &View) {
        if self.drawn != v.bird {
            self.bird.setImage(image(&v.bird).as_deref());
            self.drawn.clone_from(&v.bird);
        }
        self.name.setStringValue(&NSString::from_str(&v.name));
        self.line.setStringValue(&NSString::from_str(&v.line));
        self.line.setTextColor(Some(&color(&v.line_color)));
        self.count.setStringValue(&NSString::from_str(&v.count));
        self.target.ivars().request.replace(v.ask.as_ref().map(|a| a.id.clone()));
        self.count.setHidden(v.ask.is_some());
        for b in [&self.allow, &self.deny] {
            b.setHidden(v.ask.is_none());
        }
        if let Some(Ask { approve, deny, fill, ink, enabled, .. }) = &v.ask {
            // The mark tells them apart without the colour, as in the pill.
            title(&self.allow, &format!("✓ {approve}"), ink);
            self.allow.setBezelColor(Some(&color(fill)));
            title(&self.deny, &format!("✕ {deny}"), "#ffffff");
            self.allow.setEnabled(*enabled);
            self.deny.setEnabled(*enabled);
        }
    }
}

fn color(hex: &str) -> Retained<NSColor> {
    let [r, g, b] = rgb(hex);
    NSColor::colorWithSRGBRed_green_blue_alpha(r, g, b, 1.0)
}

fn image(base64: &str) -> Option<Retained<NSImage>> {
    let data = NSData::initWithBase64EncodedString_options(
        NSData::alloc(),
        &NSString::from_str(base64),
        NSDataBase64DecodingOptions::empty(),
    )?;
    let image = NSImage::initWithData(NSImage::alloc(), &data)?;
    image.setSize(BIRD);
    Some(image)
}

fn label(size: f64, weight: f64, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let l = NSTextField::labelWithString(ns_string!(""), mtm);
    l.setFont(Some(&NSFont::systemFontOfSize_weight(size, weight)));
    l.setTextColor(Some(&color("#ffffff")));
    l.setUsesSingleLineMode(true);
    l.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
    // A long text is cut: it never widens the item.
    l.setContentCompressionResistancePriority_forOrientation(1.0, objc2_app_kit::NSLayoutConstraintOrientation::Horizontal);
    l
}

fn button(target: &Target, tag: isize, mtm: MainThreadMarker) -> Retained<NSButton> {
    let target: &AnyObject = target;
    // SAFETY: Target has `touched:`, and Bar keeps it alive as long as the button.
    let b = unsafe { NSButton::buttonWithTitle_target_action(ns_string!(""), Some(target), Some(sel!(touched:)), mtm) };
    b.setTag(tag);
    b
}

fn title(b: &NSButton, text: &str, ink: &str) {
    // SAFETY: AppKit's own attribute names, each with the type it wants.
    let attributes = unsafe {
        NSDictionary::<NSString, AnyObject>::from_slices(
            &[NSForegroundColorAttributeName, NSFontAttributeName],
            &[&*color(ink) as &AnyObject, &*NSFont::systemFontOfSize_weight(15.0, NSFontWeightMedium) as &AnyObject],
        )
    };
    // SAFETY: as above.
    let text = unsafe { NSAttributedString::new_with_attributes(&NSString::from_str(text), &attributes) };
    b.setAttributedTitle(&text);
}

fn holder(views: &[&NSView], mtm: MainThreadMarker) -> Retained<NSView> {
    let h = NSView::new(mtm);
    h.setTranslatesAutoresizingMaskIntoConstraints(false);
    for v in views {
        v.setTranslatesAutoresizingMaskIntoConstraints(false);
        h.addSubview(v);
    }
    h
}
