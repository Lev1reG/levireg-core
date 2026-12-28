# Content is read at build time and shown after a Publish

The personal website is a static Astro site on Netlify. It reads Content from this service only while it is being built. It does not read Content at request time or in the browser. A Superadmin edits Content freely, then runs Publish, which calls a Netlify build hook to rebuild the site. Editing Content does not trigger a rebuild, so one Publish can cover a batch of edits.

The alternatives were server-side rendering or fetching Content in the browser. Both make every page view depend on this service and its database, and both add JavaScript or a server runtime to a site built to ship static markup.

This has costs. An edit is invisible until the next Publish, and Publish always shows whatever Content holds at that moment. The one exception is a Blog, which is either Draft or Ready: a Publish leaves Drafts out, because long writing is rarely finished in one sitting. A Ready Blog has no second working copy, so an edit to it goes out with the next Publish, finished or not. If this service is down during a build, the build fails, and Netlify keeps serving the last deploy. Reading Content needs no auth because the build runs without a Session.
