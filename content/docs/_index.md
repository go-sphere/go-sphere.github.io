---
title: Docs
weight: 10
---

Sphere is a thin integration layer for Protobuf-first Go services. It provides contracts, adapters, code generators, and project templates that compose mature Go tools instead of hiding them behind a large framework.

The CLI is intentionally small. After a project is created, the normal workflow is driven by the generated Makefile, Buf, Go, [Silk](https://github.com/wireinject/silk) (a lightweight alternative to Wire), Swag, Docker, and the third-party libraries selected by the template.

Generated HTTP code targets [`httpx`](https://github.com/go-sphere/httpx). See [HTTP Runtime](/docs/guides/http-runtime).

<!--more-->

{{< cards >}}
  {{< card link="getting-started" title="Getting Started" icon="rocket" >}}
  {{< card link="concepts" title="Core Concepts" icon="layers" >}}
  {{< card link="components" title="Components & Tools" icon="layout-template" >}}
  {{< card link="guides" title="Guides" icon="book-open" >}}
{{< /cards >}}
