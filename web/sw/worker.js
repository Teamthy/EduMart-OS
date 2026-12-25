// The service worker. It keeps the offline page, and only that page, on the phone, so a saved
// set opens with no connection. Nothing from the API is ever cached: questions live encrypted in
// IndexedDB, and answers must not be found in a cache. Built by scripts/build-sw.mjs.
import { cleanupOutdatedCaches, matchPrecache, precacheAndRoute } from "workbox-precaching";
import { registerRoute } from "workbox-routing";

cleanupOutdatedCaches();
// `set` says which saved set is open, `dpl` is the host's deployment marker. Any other query
// (Next's own `_rsc` data requests) goes to the network.
precacheAndRoute(self.__PRECACHE__, { ignoreURLParametersMatching: [/^set$/, /^dpl$/] });

// Any other page comes from the network. With no connection the offline page stands in for it.
registerRoute(
  ({ request }) => request.mode === "navigate",
  async ({ request }) => {
    try {
      return await fetch(request);
    } catch (error) {
      const page = await matchPrecache("/offline");
      if (page) return page;
      throw error;
    }
  },
);

// Takes charge of the page that installed it, which may go offline without another load. A new
// version waits for the old pages to close, so a page never loses files it is still using.
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));
