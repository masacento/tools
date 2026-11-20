use dioxus::document::eval;
use dioxus::prelude::*;
use std::sync::Arc;

use crate::pdf::PdfDocument;

#[component]
pub fn PdfReader(doc: Arc<PdfDocument>) -> Element {
    let src = doc.pdf_url().to_string();

    use_effect(move || {
        eval(focus_pdf_script());
    });

    rsx! {
        div {
            class: "reader pdf-reader",
            iframe {
                id: "pdf-iframe",
                tabindex: "0",
                src: "{src}",
                onload: move |_| {
                    eval(focus_pdf_script());
                },
            }
        }
    }
}

fn focus_pdf_script() -> &'static str {
    r#"
    (function () {
        var focusPdf = function () {
            var frame = document.getElementById("pdf-iframe");
            if (!frame) return;
            frame.focus();
            try {
                if (frame.contentWindow) frame.contentWindow.focus();
            } catch (_) {}
        };
        focusPdf();
        setTimeout(focusPdf, 50);
        setTimeout(focusPdf, 250);
        setTimeout(focusPdf, 750);
    })();
    "#
}

#[cfg(test)]
mod tests {
    use super::focus_pdf_script;

    #[test]
    fn pdf_focus_script_targets_iframe() {
        let script = focus_pdf_script();
        assert!(script.contains("pdf-iframe"));
        assert!(script.contains("contentWindow"));
        assert!(script.contains("focus"));
    }
}
