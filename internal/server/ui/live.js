// Every page listens to the event stream (hx-ext="sse" on the body) and
// fetches its <live-part> again when a PR changes or the stream opens.
//
// Browsers allow six connections per server, shared by all tabs, so
// hidden tabs must let go of theirs or a seventh tab would hang. The SSE
// extension closes and opens its stream on these two events.
//
//	tab hidden   close the stream
//	tab shown    open it; opening fetches what changed meanwhile
function followVisibility() {
  const event = document.hidden ? "htmx:beforeCleanupElement" : "htmx:afterProcessNode";
  htmx.trigger(document.body, event);
  if (!document.hidden) {
    htmx.trigger(document.querySelector("live-part"), event); // listen on the new stream
  }
}
document.addEventListener("visibilitychange", followVisibility);
document.addEventListener("htmx:load", (loaded) => {
  if (loaded.target === document.body && document.hidden) {
    followVisibility(); // opened in the background
  }
});

// HTMX keeps open reply boxes when the live part is replaced. Once a reply
// is recorded, its box is emptied and folded up.
document.addEventListener("htmx:afterRequest", (sent) => {
  if (sent.detail.successful && sent.target.matches(".reply-box")) {
    sent.target.reset();
    sent.target.closest("details").open = false;
  }
});
