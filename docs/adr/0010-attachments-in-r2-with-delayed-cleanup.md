# Attachments live in Cloudflare R2 and unused ones are deleted late

Attachments uploaded for Blogs are stored in Cloudflare R2, not in Postgres or on the VPS disk. The free tier covers this site, and Attachments stay reachable when the VPS is down. Uploads pass through this service instead of going from the browser straight to R2, so the file type is checked before anything becomes public and R2 needs no CORS setup.

A daily job deletes an Attachment only after no Blog has pointed at it for 7 days and a Publish has happened since it became unused. Deleting it at once would be simpler, but the website is static (ADR 0009): the version visitors see keeps pointing at the old Attachment until it is rebuilt, so they would get a broken picture.

## Consequences

- Attachments have their own endpoint, separate from Content, but the job only knows about Blogs. Anything else that starts using Attachments must be added to the job's check first, or its Attachments will be deleted.
- A Publish counts once Netlify accepts it. If builds then keep failing for more than 7 days, the old website can lose Attachments.
- Serving Attachments from `assets.levireg.dev` requires the `levireg.dev` DNS zone to be on Cloudflare. The default `r2.dev` address is rate-limited and not meant for production.
