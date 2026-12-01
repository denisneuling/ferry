# Changelog

What changed in each release of ferry, written by semantic-release from the
Conventional Commits since the one before. Until 1.0, a minor version may
change the API, the settings or the chart's values; such changes are listed
under BREAKING CHANGES.

## [0.14.0](https://github.com/denisneuling/ferry/compare/v0.13.0...v0.14.0) (2026-12-01)

### Features

* thumbnails of films, a frame decoded by FFmpeg as WebAssembly ([b226085](https://github.com/denisneuling/ferry/commit/b2260851cc3ad51f2b1be30d53be7b6e4f03151f))

### Bug Fixes

* ship the licences of the WASI SDK's C library with both modules ([baec001](https://github.com/denisneuling/ferry/commit/baec00100f5b56798a60f70907e6f70932bbca6c))

## [0.13.0](https://github.com/denisneuling/ferry/compare/v0.12.0...v0.13.0) (2026-11-24)

### Features

* every sheet of a workbook, chosen by tabs above the table ([10b81a9](https://github.com/denisneuling/ferry/commit/10b81a9eae712d5259f2c4498c885bfdd585e0cb))
* read EPUB books in the preview, chapter by chapter ([12caa79](https://github.com/denisneuling/ferry/commit/12caa79579ab6fb6e7aff83dd8409d587e9471bc))
* the text of PowerPoint and OpenDocument presentations ([36c37af](https://github.com/denisneuling/ferry/commit/36c37af8264906af967e1ba00fe803bb196e7dc1))
* unpack ZIP files on the share, and save a selection as one ([cb36ce8](https://github.com/denisneuling/ferry/commit/cb36ce8102eb1f8fb45b71dccb67e21f31cf8502))
* uploads in pieces that go on after a broken connection or a reload ([7a962b9](https://github.com/denisneuling/ferry/commit/7a962b98debc084b39096533a06aaaca16744b93))

### Bug Fixes

* one step at a time per upload in pieces ([6c775ea](https://github.com/denisneuling/ferry/commit/6c775ea0aa3bc243cd1b91227347d8e5b6067e56))
* unpack archives from Windows that write backslashes as separators ([bcb3155](https://github.com/denisneuling/ferry/commit/bcb315562354a95f53a6c03e89ce5d0e93749384))

## [0.12.0](https://github.com/denisneuling/ferry/compare/v0.11.0...v0.12.0) (2026-11-24)

### Features

* add up a folder's size on request ([eb24ed0](https://github.com/denisneuling/ferry/commit/eb24ed03df474954818a168d54d57b413fec484e))
* **ui:** favourites and recently used folders and files ([9305a04](https://github.com/denisneuling/ferry/commit/9305a04ec05a6dbbc7d3e0e7fd4837429245cc9b))
* **ui:** Markdown laid out, source code coloured, and new text files ([a604625](https://github.com/denisneuling/ferry/commit/a60462558cfc8f0a041c98b49e5ad005cedc3e7a))
* **ui:** rename several entries by a pattern ([179312c](https://github.com/denisneuling/ferry/commit/179312c74e80f069c7c821a34b3eaab2a96ebd72))
* **ui:** slideshow, full screen, turning and swiping pictures, and sorting by date taken ([0683fad](https://github.com/denisneuling/ferry/commit/0683fad91679789eca20f8a968ed9d91bfb6f9e8))

### Bug Fixes

* **ui:** keep a folder's star on the line of its title ([94373f1](https://github.com/denisneuling/ferry/commit/94373f1d91b284fe82ae9959e275fe997b4049fb))

## [0.11.0](https://github.com/denisneuling/ferry/compare/v0.10.0...v0.11.0) (2026-11-24)

### Features

* the first sheet of Excel and OpenDocument spreadsheets as a table ([0dc5b30](https://github.com/denisneuling/ferry/commit/0dc5b3032990066b2ca21c5661115c57afe0c177))
* **ui:** subtitles next to a video play with it ([ec9cd27](https://github.com/denisneuling/ferry/commit/ec9cd27dce71dd6aac3fb9ad71b3b1327794fb09))
* **ui:** zoom and move pictures in the preview ([0a29bda](https://github.com/denisneuling/ferry/commit/0a29bdae58f0e64831ad89dbd3ca51a3493d4317))

## [0.10.0](https://github.com/denisneuling/ferry/compare/v0.9.1...v0.10.0) (2026-11-23)

### Features

* edit text files in the preview ([6466207](https://github.com/denisneuling/ferry/commit/6466207f5e9f9cbcb9ed3669130aa5bd9c51fff0))
* look into ZIP archives, and open or download one file from them ([ad0bc73](https://github.com/denisneuling/ferry/commit/ad0bc73f65a3ab962ca9d93d36995d9ec6fbca3c))
* thumbnails and previews of raw photos and TIFF images ([3cee024](https://github.com/denisneuling/ferry/commit/3cee024738b8e9a610a4d08f0e56f9152aba4b5b))
* thumbnails of documents and books, and the text of Word and OpenDocument files ([5fdc3af](https://github.com/denisneuling/ferry/commit/5fdc3afeb2b04c18a79a97aad45e50427deed03c))
* **ui:** CSV and TSV files as a table in the preview ([2ec8214](https://github.com/denisneuling/ferry/commit/2ec8214ccff52d05cb1147f0d448e4ed3321da03))
* **ui:** play a folder's recordings as a playlist ([c8f7ba0](https://github.com/denisneuling/ferry/commit/c8f7ba01014efd3c8a8434f7833489492178f130))
* **ui:** thumbnails of MP4 and QuickTime videos from the cover they carry ([e02bc00](https://github.com/denisneuling/ferry/commit/e02bc009fb1124c828ae4a4790baa0c046e54532))

## [0.9.1](https://github.com/denisneuling/ferry/compare/v0.9.0...v0.9.1) (2026-11-23)

### Bug Fixes

* **preview:** compile once for a CPU the image's code was not made for ([d905116](https://github.com/denisneuling/ferry/commit/d9051161ab62c4ea884cfd8854d3436d5dd03e02))

## [0.9.0](https://github.com/denisneuling/ferry/compare/v0.8.0...v0.9.0) (2026-11-23)

### Features

* copy within a share, and restore a version as a copy ([586b33f](https://github.com/denisneuling/ferry/commit/586b33fcd10bb6cf7811a345cc8e5079b69e0c6b))
* search for names below a folder ([72e6a79](https://github.com/denisneuling/ferry/commit/72e6a797841d0b499a5e65d9357c9cceea2877bd))
* **ui:** move by dragging, upload folders, and copies in the panel ([fb56fde](https://github.com/denisneuling/ferry/commit/fb56fdec03fc68ba304067e7333577b7b98099b5))

## [0.8.0](https://github.com/denisneuling/ferry/compare/v0.7.0...v0.8.0) (2026-11-23)

### Features

* **api:** previous versions of files and folders ([e367cc4](https://github.com/denisneuling/ferry/commit/e367cc4625240b9808c4353b876e23af72f54c9e))
* **smb:** read previous versions from the server's snapshots ([5493aa4](https://github.com/denisneuling/ferry/commit/5493aa4eeced57dbc33aeafc51b5fc9d035bf955))
* **ui:** previous versions of files and folders ([9103f34](https://github.com/denisneuling/ferry/commit/9103f3475970128351df455f0a1c92f84c31f2cb))

## [0.7.0](https://github.com/denisneuling/ferry/compare/v0.6.0...v0.7.0) (2026-11-23)

### ⚠ BREAKING CHANGES

* the image is ghcr.io/denisneuling/ferry and the chart
oci://ghcr.io/denisneuling/charts/ferry. Releases already published under
ghcr.io/metapatrol stay where they are, but new ones appear only at the
new path: change the chart reference (and an image override, if you set
one) to update.

### Features

* ferry moves to github.com/denisneuling/ferry ([9ecf89d](https://github.com/denisneuling/ferry/commit/9ecf89df839188d77faf20c4a099168c2dd8961b))

## [0.6.0](https://github.com/metapatrol/ferry/compare/v0.5.1...v0.6.0) (2026-11-23)

### Features

* a time limit for each preview job, and metrics for the preview engine ([60ace8d](https://github.com/metapatrol/ferry/commit/60ace8db06722a25027553fb1a1c154e55f3d505))

### Performance Improvements

* remember for a while which files make no thumbnail ([dce0f63](https://github.com/metapatrol/ferry/commit/dce0f639367ecd3e61c62e4b3e0128b1e5a4c4a3))

## [0.5.1](https://github.com/metapatrol/ferry/compare/v0.5.0...v0.5.1) (2026-11-22)

### Bug Fixes

* **release:** write the HEIF assets into the directory asked for ([3bf9a69](https://github.com/metapatrol/ferry/commit/3bf9a69b56a31dc997ef018735ccb0af1b95d9b9))

## [0.5.0](https://github.com/metapatrol/ferry/compare/v0.4.1...v0.5.0) (2026-11-22)

### Features

* show a PDF's first page as its thumbnail ([9a115b4](https://github.com/metapatrol/ferry/commit/9a115b426df23655927a34874b3cfc343ee69fb3))
* show HEIC photos as thumbnails and in the preview ([41f2436](https://github.com/metapatrol/ferry/commit/41f243627e66f8e75cf19202cd77e14732d59768))

## [0.4.1](https://github.com/metapatrol/ferry/compare/v0.4.0...v0.4.1) (2026-11-22)

### Bug Fixes

* **chart:** roll the pod with the cache on instead of recreating it ([83f0dc6](https://github.com/metapatrol/ferry/commit/83f0dc6793d78205f082c1645c859701ea740fcc))

## [0.4.0](https://github.com/metapatrol/ferry/compare/v0.3.0...v0.4.0) (2026-11-22)

### Features

* a cache of thumbnails and details in a directory ([ad45120](https://github.com/metapatrol/ferry/commit/ad451200f7be3e2faf200a8f955895febc4a3446))
* keep thumbnails and details in an optional cache on a volume ([cd8f6a4](https://github.com/metapatrol/ferry/commit/cd8f6a4a21d90907262c011bed376d86cc73b5f8))
* show the cover a recording carries as its thumbnail ([dfc8062](https://github.com/metapatrol/ferry/commit/dfc8062a6abafd9374598b64472bd653af546a45))

## [0.3.0](https://github.com/metapatrol/ferry/compare/v0.2.0...v0.3.0) (2026-11-22)

### Features

* a few SMB connections per login, one kept for browsing ([1cc0d38](https://github.com/metapatrol/ferry/commit/1cc0d386f6358485e605e90120697211b93e358b))
* download several entries or folders as one ZIP ([20daf8b](https://github.com/metapatrol/ferry/commit/20daf8b4843ee45026dbaf8e78a1d073f870e63d))
* keep thumbnails and details in the browser until the file changes ([31adac1](https://github.com/metapatrol/ferry/commit/31adac133a9af8d1ac7a6c7eefa4d076cf54652c))
* **ui:** load the next and the previous image ahead in the preview ([c112075](https://github.com/metapatrol/ferry/commit/c11207577e27ea2383780b2e2b6fcebccf8cecd0))
* **ui:** show a folder seen a moment ago at once when going back ([903a79d](https://github.com/metapatrol/ferry/commit/903a79df641387715a6b89093b64fc7e732dce89))

## [0.2.0](https://github.com/metapatrol/ferry/compare/v0.1.0...v0.2.0) (2026-11-22)

### Features

* show what a file says about itself in the details ([06a51d6](https://github.com/metapatrol/ferry/commit/06a51d6f625762832ac4d2fefc5c47dfa521c617))
* **ui:** show a share's free space, as the server reports it ([b93f30c](https://github.com/metapatrol/ferry/commit/b93f30c50d59d079f30103076b5005870ebd3bb6))
* **ui:** the free-space bar says what it shows ([39c7e2a](https://github.com/metapatrol/ferry/commit/39c7e2a7e08152a65af1020917cd2de0a1a2378f))

### Bug Fixes

* **deps:** regenerate the API code with oapi-codegen v2.9.0 ([e66ad0e](https://github.com/metapatrol/ferry/commit/e66ad0e88e5576eadddb175fb0f58bd5a9062d63))
* **deps:** update module github.com/oapi-codegen/oapi-codegen/v2 to v2.9.0 ([9291b17](https://github.com/metapatrol/ferry/commit/9291b170492869c7fe9345c8ffe1244b8529b309))
* **listing:** large folders open, streamed and rendered as they scroll ([47d7393](https://github.com/metapatrol/ferry/commit/47d73930e8439f5c1f218b8eb29f3387dd518e70))
* regenerate api/v1 after #22 and #25 crossed, and let the server test clean up ([4875753](https://github.com/metapatrol/ferry/commit/48757534f7349059f7556d63699539274e11d457))
* **release:** attach SHA256SUMS to the Forgejo release ([0ed4dc3](https://github.com/metapatrol/ferry/commit/0ed4dc36270bd24105a9f2891c4b4d8a255ce639))
* TestEndToEnd's cleanup signs in again ([fe7a111](https://github.com/metapatrol/ferry/commit/fe7a1111b2126129cb2d89bd95a7193014bcbf41))
* **ui:** actions on many entries say how many, and keep to the bounds ([b65e653](https://github.com/metapatrol/ferry/commit/b65e65371c50819ffd41f9c941106327fbb849b4))
* **ui:** ferry's own favicon and app icons ([3411a52](https://github.com/metapatrol/ferry/commit/3411a52d85f22b4290b06e10c744fea412125b16))
* **ui:** the ferry logo is a link to the shares ([339ec1a](https://github.com/metapatrol/ferry/commit/339ec1a60ded0eb630fbe6537e257e5c6ea3e164))

## [0.1.0](https://github.com/metapatrol/ferry/compare/v0.0.0...v0.1.0) (2026-11-21)

### Features

* first public release ([3c4f9b8](https://github.com/metapatrol/ferry/commit/3c4f9b8dbeda2a1986ae0b7b2f35b4a5db980dec))

### Bug Fixes

* **smb:** an abandoned request no longer ends the session ([5abb3f0](https://github.com/metapatrol/ferry/commit/5abb3f0b767f448b9be64d0f3ec18a90848eb579))
* **ui:** the filmstrip no longer cuts off its start on phones ([c64219e](https://github.com/metapatrol/ferry/commit/c64219e8fa94c7d0b80a430c2e453654bc788222))
* **ui:** the login's ferry stays clear of the text, the filmstrip shows its places ([0aa8268](https://github.com/metapatrol/ferry/commit/0aa826840300a60a5b4712268ea935471c109032))
