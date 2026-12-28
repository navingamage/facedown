# facedown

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

session-reminder  text message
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

Go 1.26 or newer. There are no other dependencies and it never uses the network.

## Use

```bash
facedown demo                                  # two built-in sets, nothing to set up
facedown check messages.json
facedown check ios/en.lproj/Localizable.strings app/src/main/res/values/strings.xml
facedown check emails/*.eml
facedown preview messages.json                 # a web page to show whoever writes the messages
```

`check` exits 1 when a message gives something away. `--strict` fails on hints
too, and `--json` prints the report for another program.

## Your messages

Email files, Apple `.strings` and `.xcstrings`, and Android `strings.xml` are
read as they are. In a strings file, only entries with a word such as `notif`,
`push`, `sms` or `remind` in the name are taken for messages. Use `--match` to
choose others.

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

- **samples** are the real values of a placeholder. Every one is tried, because
  the template can be harmless when one clinic's name is not.
- **words** are names that mean something to people near you: a clinic, a group,
  a street. They count in every language.
- **allow** accepts a finding on purpose. It has to say why.

## What it looks for

Ten subjects: abuse, health, addiction, sexuality and gender, immigration, the
law, money, work, dating and belief. It also notices sign-in codes, amounts,
street addresses, and placeholders such as `{{message}}` that will hold whatever
somebody typed. `facedown words` prints the list, and
[how it decides](docs/how-it-decides.md) explains the rest.

## What it cannot do

It matches words. It does not understand sentences, so a passing check is not
proof that a message is safe. The built-in words are English. Messages in other
languages are checked only for amounts, codes, placeholders and your own words,
and the report says how many there were.

The people best placed to say what is dangerous are the ones who receive the
messages. Ask them, and add what they tell you to `words`.

## Licence

MIT
