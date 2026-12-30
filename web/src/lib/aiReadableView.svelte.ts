// Whether the "Let the AI agent read this" page is on screen. It is a page over whichever screen was there, and closing it returns to it.
let open = $state(false);
export const aiReadableView = {
  get open() { return open; },
  show() { open = true; },
  close() { open = false; }
};
