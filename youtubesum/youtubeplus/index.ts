import { fetchTranscript } from "youtube-transcript-plus";

// Fetch transcript using default settings
fetchTranscript("YzKtlgJ96Wk").then(console.log).catch(console.error);
