# Contributing

Words, languages, file formats and bug reports are all welcome. You do not have
to write Go to help: the words are in JSON files.

```bash
git clone https://github.com/navingamage/facedown && cd facedown
make test
make demo
```

There are no dependencies beyond Go's standard library, and it should stay that
way.

## Words

English words are in `internal/reveal/topics.json`. Every other language has a
file in `internal/reveal/words`.

- **tells** gives something away by itself, to anybody who reads it.
- **hints** depends on who is looking and what else they know.
- `*` at the end lets the word go on: `diabet*` finds *diabetes* and *diabetic*.
- Write a word in lower case unless its capitals matter, as in `PrEP`.

Before adding a word to **tells**, think of the most ordinary message it could
appear in. A tool that cries wolf gets switched off, and then it protects nobody.
If there is such a message, use a longer phrase or leave the word out, and add
the message to `TestOrdinaryMessages`.

If you belong to a group these messages are about, or work with one, your sense
of what is dangerous matters more than anything already in the list.

## A new language

1. Copy `internal/reveal/words/es.json` to a file named after the language's two
   letter code, and translate it. Do not translate word by word. Write what
   people really send.
2. `about` holds the words that show what a message is for. `open` and `say` make
   up the suggested wording.
3. Add a few lines to the tests in `internal/reveal/langs_test.go`: messages that
   must be caught, and ordinary ones that must not.

The tests check that every suggestion passes the check itself.

## Where things are

| | |
|---|---|
| `internal/message` | reads messages out of files, with their line numbers |
| `internal/reveal` | works out what a locked phone shows and what that tells |
| `internal/report` | text, HTML and GitHub output |
| `internal/demo` | the two built-in sets |
