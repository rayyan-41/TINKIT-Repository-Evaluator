# fixture-polyglot-monorepo

Design doc §14: tests applicability under ambiguity.

Three services in three ecosystems plus an IaC directory, none of them at the
repository root:

| Path | Ecosystem |
|---|---|
| `services/api-python/` | FastAPI + SQLAlchemy, `requirements.txt` |
| `services/web-node/` | Express + Prisma, `package.json` |
| `services/billing-java/` | Spring Boot + JPA, `pom.xml` |
| `infra/` | Terraform |

What it is here to catch:

- **Manifests below the root.** Nothing this repository needs is in its top
  directory. A detector or adapter that only looks at the root sees an empty
  repository and reports every category `not_applicable`.
- **Competing frameworks.** Two web frameworks and two ORMs are present at
  once, so no single "the framework" answer is correct, and the API and
  database categories have to report both.
- **Mixed language shares.** No language holds a majority, which is the case
  the language-share statistics and the SAST applicability rule are most likely
  to get wrong.
- **Code organization.** The top level groups by service, which is neither of
  the two patterns §7 names, so classification correctly falls through to
  `flat` at low confidence and every shardable category falls back to
  `size_pagination` (§7.4). A repository that reported `domain_organized` here
  on the strength of `services/` and `infra/` would then group its shards by a
  structure that is not there.
