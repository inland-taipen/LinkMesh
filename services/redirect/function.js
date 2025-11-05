function handler(event) {
  // MVP: pass-through; CloudFront forwards to origin which handles alias lookup and 302.
  return event.request;
}
