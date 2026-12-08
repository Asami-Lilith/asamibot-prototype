# Third-party notices

## Kaomoji data

`src/kaomoji/data.json` is a curated subset of the FontVibe Kaomoji Dataset.

Kaomoji data from [FontVibe](https://fontvibe.ai/tools/kaomoji) — [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

- Source repository: <https://github.com/Funovate/fontvibe-kaomoji>
- License: <https://creativecommons.org/licenses/by/4.0/>

Changes made for this project: selected a QQ-friendly subset, regrouped entries by emotion,
removed entries that did not render reliably in QQ, and added group labels and usage notes.
The selection and annotations are distributed under the same CC BY 4.0 terms.

The attribution above is also repeated in the project README and in `src/kaomoji/data.json`
(`source.attribution`), so it stays visible when the data file is copied on its own.

## AIGenGTu meme archive

The `qq_sticker` archive source reads a local copy of `aigengtu_deepseek_archive`, which was built from the public
index and images at <https://aigengtu.com> (GengJing / 梗鲸), DeepSeek娘 category. The archive
(about 3 GB) is **not** distributed with this repository; only the reader code is included.
Images and captions belong to their original authors and the site. Keep the source attribution,
and use the takedown page (<https://aigengtu.com/takedown>) for removal requests.

## Bangumi data

The optional Bangumi tools read a local SQLite database built from the public
[bangumi/Archive](https://github.com/bangumi/Archive) Wiki data export. The archive, dump and
database are **not** distributed with this repository; `scripts/bangumi-import.mjs` builds them
locally. Keep the「Bangumi 番组计划」attribution when showing this data.

## QQ API documentation

`skills/qq-api-v2/` is a local offline copy of Tencent's QQ Bot OpenAPI documentation. It is
excluded from git via `.gitignore` and is not part of the distributed package. Refer to the
official documentation for the authoritative, current version.
