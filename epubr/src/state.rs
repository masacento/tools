#[derive(Debug, Clone, Default)]
pub struct ReaderState {
    pub current_spine: usize,
    pub current_page: usize,
    pub pages_in_current_spine: usize,
    /// True when the current spine document uses vertical writing
    /// (`writing-mode: vertical-rl`, common for Japanese books).
    /// Determined at runtime from the iframe's computed style.
    pub is_vertical: bool,
}
