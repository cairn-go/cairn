# Cairn

- What it is, the checks and the layout: [README.md](README.md).
- The words to use, in code and documents: [GLOSSARY.md](GLOSSARY.md).
- Why the main choices were made: [docs/adr](docs/adr). Read the one that covers what you are about to change, and add one when you take a decision that is costly to undo and that a reader would wonder about.
- How to write code: the skills in `.agents/skills`. Load those that match the task. They speak to any application built on Cairn: keep their examples neutral, and change them with the code that they describe.
- What a package keeps of its ABP original: its `PORTING.md`. To port another, the skill port-abp-package.
- Everything here is public, and read without what surrounded its writing: write the reason of a choice where it applies, never the number of a private ticket, and keep to made-up names in the examples. `make names` checks it.
