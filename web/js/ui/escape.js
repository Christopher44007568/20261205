export function escapeHtml(text) {
	return String(text).replace(/[&<>"']/g, (ch) => (
		{ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]
	));
}
