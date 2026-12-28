# levireg-core

Backend service for the personal website. Serves the JSON API consumed by the site frontend.

## Language

**API envelope**:
The fixed shape `{code, message, data}` every `/api/v1` response is wrapped in. `code` is the stable contract, `message` is for humans, `data` is the payload.
_Avoid_: response wrapper, apiMsg, apiData

**Code**:
A stable, machine-readable string identifying the outcome of an API request (e.g. `ok`, `email_taken`). Clients branch on it; it never changes with wording.
_Avoid_: status, error type, apiMsg

**Field error**:
A validation message attached to a single request field, carried in the envelope's optional `errors` map.
_Avoid_: validation error, form error

**Pagination meta**:
The envelope's optional `meta` object on list responses: the current `page`, the `per_page` size, and the `total` number of matching items.
_Avoid_: page info, paging, cursor

**Liveness probe**:
`/healthz`, which reports only that the process is up. Outside the API envelope on purpose.
_Avoid_: health check, readiness, heartbeat

**Readiness probe**:
`/readyz`, which reports whether the service can reach its dependencies (the database). Outside the API envelope, like the liveness probe.
_Avoid_: health check, deep health

**User**:
A person known to the service. Identified by a unique username; also has an email and a display name. Is either a **Pending User** or an **Approved User**; only an Approved User can sign in.
_Avoid_: account, akun, member (as a synonym)

**Registration**:
Anyone, without signing in, asking to become a User. Always produces a Pending User with the Member Role. Distinct from a Superadmin creating an Approved User directly.
_Avoid_: sign-up, account request

**Pending User**:
A User created by a Registration who has not yet been approved. Cannot sign in. Holds their username and email until approved or rejected.
_Avoid_: registration request, applicant, inactive user

**Approved User**:
A User who can sign in: either approved by a Superadmin, or created directly by one.
_Avoid_: active user, verified user

**Approval**:
A Superadmin turning a Pending User into an Approved User. One-way: an Approved User never returns to pending.
_Avoid_: activation, verification

**Rejection**:
A Superadmin discarding a Pending User. The User ceases to exist; their username and email become free again.
_Avoid_: denial, ban

**Role**:
The permission level a User holds. Exactly one of **Superadmin** or **Member**.
_Avoid_: permission, group, level

**Superadmin**:
A User with full control, including Approval and Rejection of Pending Users and creating Approved Users directly.
_Avoid_: admin, root, owner

**Member**:
A User without administrative rights. Every publicly registered User is a Member.
_Avoid_: normal user, regular user, guest

**Session**:
A User's signed-in state, created by logging in and ended by logging out, by expiring, or by being displaced: a User holds at most 5 Sessions, and logging in past that ends the oldest. Expired Sessions are deleted periodically. Proven by presenting its token.
_Avoid_: login, auth token, JWT

**API spec**:
The OpenAPI document that is the authoritative contract for every endpoint: paths, request bodies, responses and the Codes each can return. If the service and the API spec disagree, it is a bug.
_Avoid_: swagger, docs, schema

**API reference**:
The human-readable page rendered from the API spec, for browsing and trying endpoints.
_Avoid_: swagger, docs, API docs

**Transaction**:
A single record of money a User received or spent, in whole Indonesian rupiah and always a positive amount. Belongs to exactly one User, one Category and one Wallet, and carries the date it happened plus an optional note. Its direction comes from its Category. Moving money between a User's own Wallets is never a Transaction.
_Avoid_: log, entry, cash flow, mutasi, record

**Wallet**:
A User's own place where money is held, such as a bank account, an e-wallet or cash. Income Transactions add to it and Expense Transactions take from it. Never shared between Users.
_Avoid_: source, account, rekening, dompet, fund

**Opening balance**:
The amount a User says a Wallet held before any of its Transactions were recorded.
_Avoid_: initial balance, saldo awal, starting amount

**Wallet balance**:
A Wallet's Opening balance plus the total of its Income Transactions minus the total of its Expense Transactions. May be negative.
_Avoid_: saldo, current balance, funds

**Direction**:
Whether money came in or went out: exactly one of **Income** or **Expense**. Held by a Category, inherited by its Transactions.
_Avoid_: type, kind, sign

**Income**:
The Direction of money a User received.
_Avoid_: pemasukkan, revenue, credit

**Expense**:
The Direction of money a User spent.
_Avoid_: pengeluaran, cost, debit

**Category**:
A User's own label for grouping Transactions, with a fixed Direction (e.g. "Gaji" is Income, "Makan" is Expense). Never shared between Users.
_Avoid_: tag, label, group

**Transaction date**:
The calendar day a Transaction happened, chosen by the User and defaulting to today in Asia/Jakarta. Decides which month the Transaction belongs to, regardless of when it was recorded.
_Avoid_: created date, timestamp

**Monthly summary**:
For one User and one month: total Income, total Expense, their difference (net), the total per Category, the Income, Expense and net per Wallet that has a Transaction that month, and the Daily total for each day that has a Transaction.
_Avoid_: report, recap, statement

**Daily total**:
For one User and one Transaction date: total Income, total Expense and their difference (net). Part of a Monthly summary; days without a Transaction have none.
_Avoid_: daily activity, aktivitas, daily recap

**Content**:
Everything shown on the public personal website that a Superadmin manages: the Hero, Work experiences, Education, Projects, Milestones and Blogs. Anyone may read it, except a Draft Blog; only a Superadmin may change it.
_Avoid_: data, CMS data, page content

**Hero**:
The single opening section of the website: rotating phrases plus a short description. There is exactly one; it is replaced, never created or deleted.
_Avoid_: banner, intro, header

**Work experience**:
One role held at one organization: company, position, period, description and Employment type. Shown in a chosen order.
_Avoid_: job, career, experience (alone)

**Employment type**:
The kind of engagement of a Work experience: exactly one of Full-Time, Part-Time, Internship, Contract or Freelance.
_Avoid_: job type, contract type

**Project**:
A piece of work shown on the website: title, description, an optional link and the technologies it used. Shown in a chosen order.
_Avoid_: portfolio item, showcase

**Education**:
One course of study: university, degree, Period and an optional link. Shown in a chosen order.
_Avoid_: school, degree (alone)

**Milestone**:
One moment in the personal Journey: title, description and Period. Shown in a chosen order.
_Avoid_: journey entry, event, timeline item

**Journey**:
The ordered list of all Milestones.
_Avoid_: timeline, history

**Period**:
Free text describing when a Work experience, Education or Milestone happened, written as it should appear (e.g. "December 2023 - Present"). Never used for ordering.
_Avoid_: date range, start/end date

**Blog**:
One piece of personal writing in English, in Markdown: title, TL;DR, Tags and an optional cover image. Is either **Draft** or **Ready**.
_Avoid_: article, post, blog (for the whole collection; say "Blogs")

**TL;DR**:
The short summary of a Blog, shown wherever the Blog is listed or shared.
_Avoid_: summary, excerpt, description

**Draft**:
A Blog that a Publish leaves out of the website. Only a Superadmin can read it.
_Avoid_: unpublished, private, hidden

**Ready**:
A Blog that the next Publish shows on the website. Being Ready does not mean it is already visible there.
_Avoid_: published, live, public

**Tag**:
A free-text label on a Blog naming what it is about. Unrelated to a budget Category.
_Avoid_: category, topic, keyword

**Attachment**:
A file a Superadmin uploaded, always a picture for now, reachable by anyone at its own address. Not Content itself: a Blog uses it by pointing at that address.
_Avoid_: image (for the uploaded file), asset, media

**Unused Attachment**:
An Attachment that no Blog, Draft or Ready, points at. Eventually removed for good.
_Avoid_: orphan, dangling file

**Publish**:
A Superadmin asking for the public website to be rebuilt so it shows the current Content. Changes to Content are invisible on the website until the next Publish. Only a Blog can be held back, by being a Draft; all other Content is always what the next Publish shows. A Publish counts once Netlify accepts the rebuild request, even if the build later fails.
_Avoid_: deploy, release, sync

**Unpublished changes**:
Whether Content has changed since the last Publish. Any change counts, even one later undone by hand, except a change to a Blog that is a Draft before and after it. Before the first Publish, there are always Unpublished changes. Never blocks a Publish.
_Avoid_: dirty, draft, pending changes, out of sync
