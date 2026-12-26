# go-sphere.github.io

The documentation of go-sphere, at <https://go-sphere.github.io/>. No other repository has a
site of its own.

| Address | Source |
|---|---|
| `/docs/` | `content/docs`, written here |
| `/REPO/` | `README.md` of the repository |
| `/REPO/page/` | `docs/PAGE.md` of the repository |

```shell
make sync   # copy the documentation of the repositories into content/
make serve  # look at the site
make check
```

## Pages of the repositories

Do not edit `content/REPO`: change the Markdown in the repository, run `make sync` and commit
the result here. The repositories have to be checked out beside this one. CI does not
run the sync, because it has only this repository.

The Markdown is written for GitHub, and `cmd/sync-docs` adapts it:

- The first heading becomes the title.
- A link to a file becomes a link to its page or, if it has none, to GitHub. A link to a file that does
  not exist is an error.
- Images are copied.
- Only files that git tracks are read. Changes that are not committed yet are included.

To add a repository, add a line to `repos` in [`cmd/sync-docs/main.go`](cmd/sync-docs/main.go). It
sets the menu as well. Keep private repositories out.

## License

**go-sphere.github.io** is released under the MIT license. [See LICENSE](LICENSE) for details.
