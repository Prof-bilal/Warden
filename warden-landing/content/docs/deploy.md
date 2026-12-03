# Deploying the documentation

The docs are part of the Next.js site, not a separate MkDocs or Jekyll project.
They live in `content/docs/*.md` and render at `/docs/<slug>`.

## Build and preview locally

```bash
npm install
npm run dev      # preview at http://localhost:3000/docs
npm run build    # production build, includes every docs route
npm run start
```

## Deploy

Deploy the site the same way as the rest of the Next.js app. No separate docs
workflow, `mkdocs.yml`, or `_config.yml` is needed.

## Adding a page

1. Add `content/docs/<slug>.md`.
2. Add the slug to `components/DocsSidebar.tsx` if it should appear in navigation.
3. Add a one-minute summary to `lib/docs-quick.ts`.
4. Link to it with a relative Markdown link (`[Label](slug.md)`), which the docs
   renderer rewrites to `/docs/<slug>`.

Keep claims aligned with the policy and test evidence pages. Do not reintroduce
the retired MkDocs configuration from older revisions.
