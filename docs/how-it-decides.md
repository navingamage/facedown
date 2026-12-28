# How it decides

## What a locked phone shows

| | iPhone | Android |
| --- | --- | --- |
| App or sender name | always | always |
| Title | about 40 characters | about 40 |
| Body | about 178 characters | about 45, more when pulled open |
| Email subject | about 80 characters | about 45 |
| Email preview | about 120 characters | about 45 |

Neither Apple nor Google publishes these figures. They change with the phone, the
text size and the version, so they are round numbers near what others have
measured. Words past the end are reported as a hint, since pulling a
notification open does not need the phone unlocked.

An email preview is the preheader if there is one, and otherwise the first words
of the body. Text hidden with CSS counts, because mail apps show it.

People can turn previews off. The name of the app or sender still shows, which
makes it the worst place for a revealing word and the hardest to change later.

## Two levels

✗ **Tells.** The word gives something away by itself: *refuge*, *methadone*,
*asylum*, *overdue*.

! **Hints.** It depends on who is looking and what else they know: *clinic*,
*advocate*, *balance*. A build passes with hints unless you ask for `--strict`.

## Placeholders

A placeholder is judged by its name. All of these are understood: `{{name}}`,
`{name}`, `${name}`, `%{name}`, `#{name}`, `%(name)s`, `<%= name %>`,
`[[name]]`, `%1$s` and `%@`.

- `{{diagnosis}}` or `{{medication}}` tells.
- `{{message}}`, `{{note}}` or `{{comment}}` tells, because nobody can check it
  before it is sent.
- `{{clinic_name}}`, `{{location}}` or `{{reason}}` hints, until its real values
  are listed under `samples`. Then each value is checked.
- `%@` and `%1$s` hint, because they have no name to go by. List their values
  under `samples` as `"message_id.1"`, or `"message_id.title.1"` when the title
  and the body each have a first one.

Every branch of a plural or select block is checked, and so is every plural form in
a strings file.

## Words run together

Text messages can only come from a short name, so senders drop the spaces.
*HarborRefuge* is searched for words inside it. So are web addresses, where
`harborrefuge.org/visit` says as much as the message does.

## Other languages

A message is judged with the words of its own language. The name it comes from is
judged with the English words as well, since names are often English.

Accents are ignored, because people leave them out of text messages. German is
the exception: ü counts as ue, or *schwül*, which is about the weather, would
become something else. *L'asile* and *dell'esame* are read as two words.

Some words were left out on purpose because they mean something ordinary as
well. German *Gericht* is a court and a dish. Italian *asilo* is asylum and a
nursery, so only phrases such as *asilo politico* count.

Your own words work in every language. In Chinese, Japanese, Thai and others
that put no spaces between words, they are found anywhere in the text.

## Fixing a message

Send only what the person needs before they unlock the phone. For a reminder that
is the time. The rest can wait until the app is open.

The suggestions keep any date and time placeholders and drop everything else.
The tests hold them to the same rules.

Two things in the phone's own tools help as well:

- On iPhone, `hiddenPreviewsBodyPlaceholder` on a notification category sets the
  words shown when previews are off.
- On Android, `VISIBILITY_PRIVATE` with `setPublicVersion` gives the lock screen
  a different notification from the one shown after unlocking. It only applies
  when the person has chosen to hide sensitive content, so do not lean on it.
