# facedown

[![CI](https://github.com/navingamage/facedown/actions/workflows/ci.yml/badge.svg)](https://github.com/navingamage/facedown/actions/workflows/ci.yml)

Shows what your notifications tell anyone who can see a locked phone.

A phone lies on a kitchen table. It lights up: *Harbor Women's Refuge. Your
counseling session is Tuesday at 2:30.* The person it was meant for is in the
next room. The person it was not meant for has just read it.

Teams check their screens for this sort of thing. The messages get written in a
template somewhere and nobody looks at them on a locked phone. `facedown` does.
It reads your push, text and email templates, works out what a locked phone would
show, and fails the build when that gives somebody away.

```
$ facedown check messages.json

session-reminder  text message  messages.json:4
  ┌────────────────────────────────────────────────┐
  │ HarborRefuge                                   │
  │ Hi Rosa, your counseling session with Sam      │
  │ Okafor is Tuesday at 2:30. Reply STOP to opt   │
  │ out.                                           │
  └────────────────────────────────────────────────┘
  ✗ "HarborRefuge" in the sender name: they are getting help with abuse
    shown even when previews are turned off
  ✗ "counseling" in the body: something about their health
  ! "{{advocate_name}}" in the body: who they are seeing
    a name can be looked up
  say instead: Reminder: {{date}}, {{time}}. Reply or call us for the details.
```

## Install

```bash
go install github.com/navingamage/facedown/cmd/facedown@latest
```

Or take a ready-made program for macOS, Linux or Windows from
[Releases](https://github.com/navingamage/facedown/releases). It needs nothing
else and never uses the network.

## Use

```bash
facedown demo                                  # two built-in sets, nothing to set up
facedown try "Your test results are ready"     # one message
facedown check .                               # find the messages in a project
facedown check messages.json
facedown check ios/en.lproj/Localizable.strings app/src/main/res/values/strings.xml
facedown check emails/*.eml
facedown preview messages.json                 # a web page to show whoever writes the messages
```

`check` exits 1 when a message gives something away. `--strict` fails on hints
too, and `--json` prints the report for another program.

<img src="docs/preview.png" width="700" alt="The preview page. Two locked phones show the same message, and beside them is what it gives away and what to say instead">

### On GitHub

```yaml
- uses: actions/checkout@v5
- uses: navingamage/facedown@v0.1.0
  with:
    files: locales emails/*.eml
```

Each finding is marked on its line in the pull request.

### In a project that already has hundreds of messages

```bash
facedown baseline .                                    # writes facedown.baseline.json
facedown check . --baseline facedown.baseline.json     # fails only on new ones
```

Commit the file and work through it when you can. The check says when something
in it has been put right.

## Your messages

These are read as they are:

| | |
|---|---|
| Web and Node | translation `.json`, nested or flat |
| Rails, Symfony | `.yml` |
| Django, WordPress, anything with gettext | `.po` |
| Java, Spring | `.properties` |
| Flutter | `.arb` |
| iPhone | `.strings`, `.xcstrings` |
| Android | `strings.xml`, with plurals and arrays |
| Email | `.eml` |

In a strings file, only entries with a word such as `notif`, `push`, `sms`,
`remind` or `mailer` in the name are taken for messages. Use `--match` to choose
others. The language comes from the name of the file or its folder.

Anything else goes in a small JSON file. Call it `facedown.json` and `facedown
check` will find it by itself.

```json
{
  "app": "Harbor",
  "files": ["emails/*.eml"],
  "messages": [
    {"id": "visit", "channel": "sms", "from": "Harbor", "body": "Your visit to {{clinic_name}} is {{date}}."},
    {"id": "reply", "channel": "push", "title": "New message", "body": "Open the app to read it."},
    {"id": "case", "channel": "email", "from": "Sam", "subject": "An update", "preheader": "Sign in to read it."}
  ],
  "samples": {"clinic_name": ["Northside", "Elm Fertility Centre"]},
  "words": {"identity": ["Kaleidoscope"]},
  "allow": [{"id": "visit", "word": "Fertility", "why": "patients choose this wording when they sign up"}]
}
```

- **files** may use `*`, and `**` for any number of folders.
- **samples** are the real values of a placeholder. Every one is tried, because
  the template can be harmless when one clinic's name is not. A placeholder
  with no name, such as `%1$s`, goes by its message and place: `"visit.1"`.
- **words** are names that mean something to people near you: a clinic, a group,
  a street. They count in every language.
- **allow** accepts a finding on purpose. It has to say why.

## What it looks for

Ten subjects: abuse, health, addiction, sexuality and gender, immigration, the
law, money, work, dating and belief. It also notices sign-in codes, amounts,
street addresses, and placeholders such as `{{message}}` that will hold whatever
somebody typed.

There are words for English, Spanish, French, German, Portuguese and Italian.
`facedown words --lang es` prints a list, and
[how it decides](docs/how-it-decides.md) explains the rest.

## What it cannot do

It matches words. It does not understand sentences, so a passing check is not
proof that a message is safe. The English list is the longest. The others are
younger and have not been checked by the people who would know best, so
[corrections are very welcome](CONTRIBUTING.md). Messages in any other language
are checked only for amounts, codes, placeholders and your own words, and the
report says how many there were.

The people best placed to say what is dangerous are the ones who receive the
messages. Ask them, and add what they tell you to `words`.

## Taking part

Adding a word or a language means editing one JSON file.
[CONTRIBUTING.md](CONTRIBUTING.md) says how.

## Licence

MIT
