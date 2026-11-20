use dioxus::document::eval;
use dioxus::prelude::*;
use std::sync::Arc;

use crate::epub::EpubBook;

#[component]
pub fn Reader(book: Arc<EpubBook>) -> Element {
    let src = book.bibi_url().to_string();

    use_effect(move || {
        eval(focus_reader_script());
    });

    rsx! {
        div {
            class: "reader bibi-reader",
            iframe {
                id: "reader-iframe",
                tabindex: "0",
                src: "{src}",
                onload: move |_| {
                    eval(focus_reader_script());
                },
            }
        }
    }
}

fn focus_reader_script() -> &'static str {
    r#"
    (function () {
        var focusReader = function () {
            var frame = document.getElementById("reader-iframe");
            if (!frame) return;
            frame.focus();
            try {
                if (frame.contentWindow) frame.contentWindow.focus();
            } catch (_) {}
        };
        focusReader();
        setTimeout(focusReader, 50);
        setTimeout(focusReader, 250);
        setTimeout(focusReader, 750);
    })();
    "#
}

#[cfg(test)]
mod tests {
    use super::focus_reader_script;
    use crate::epub::EpubBook;
    use std::path::Path;

    #[test]
    fn reader_uses_bibi_runtime_url() {
        let book = EpubBook::open(Path::new("ai.epub")).unwrap();
        let url = book.bibi_url();

        assert!(url.starts_with("bibi://"));
        assert!(url.contains("/bibi/index.html"));
        assert!(url.contains("?book="));
        assert!(url.contains("bibi-bookshelf"));
    }

    #[test]
    fn reader_focus_script_targets_iframe() {
        let script = focus_reader_script();
        assert!(script.contains("reader-iframe"));
        assert!(script.contains("contentWindow"));
        assert!(script.contains("focus"));
    }
}
