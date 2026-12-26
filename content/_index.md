---
title: Sphere
hero:
  title: Thin integration layer for definition-driven development
  text: Compose mature Go tools with Protobuf contracts, small adapters, code generators, templates, and Makefile-driven workflows.
  command: go install github.com/go-sphere/sphere-cli@latest
  actions:
    - text: Get started
      link: /docs/getting-started/quickstart
  source:
    name: proto/note/v1/note.proto
    lang: protobuf
    code: |
      service NoteService {
        rpc GetNote(GetNoteRequest) returns (GetNoteResponse) {
          option (google.api.http) = {get: "/v1/notes/{id}"};
        }
      }

      message GetNoteRequest {
        int64 id = 1 [(sphere.binding.location) = BINDING_LOCATION_URI];
      }

      enum NoteError {
        NOTE_ERROR_UNSPECIFIED = 0;
        NOTE_ERROR_NOT_FOUND = 1 [(sphere.errors.options) = {status: 404}];
      }
  traces:
    - name: protoc-gen-sphere
      text: HTTP handlers and routes
    - name: protoc-gen-sphere-binding
      text: Struct tags for the path, the query and headers
    - name: protoc-gen-sphere-errors
      text: Go errors with a status and a code
    - name: swag
      text: OpenAPI documents
features:
  - title: Protocol-First Design
    text: Use Protobuf as the service contract. Generate transport glue, binding metadata, typed errors, and documentation from the same source.
    link: /docs/concepts/protocol-and-codegen
  - title: Replaceable Defaults
    text: Official templates pick net/http, Ent or protent, Silk, Buf, and Swagger, but those choices remain visible and replaceable.
    link: /docs/concepts/philosophy
  - title: Makefile Workflow
    text: The CLI creates a project; the generated Makefile owns init, generation, formatting, linting, running, and builds.
    link: /docs/concepts/makefile-contract
  - title: Focused Code Generation
    text: The protoc-gen-sphere ecosystem creates repeatable plumbing while business logic stays in ordinary Go packages.
    link: /docs/components
  - title: Structured Error Handling
    text: Define error enums in protobuf with automatic HTTP status mapping, and get consistent JSON responses.
    link: /docs/guides/error-handling
  - title: Customizable Stack
    text: Swap routers, persistence, dependency injection, documentation, or deployment flow while keeping the same project contracts.
    link: /docs/guides/customizing-stack
---
