## What this PR is about

- What changed: (one or two sentences on what is different for the user)
- Why it is needed: (who was stuck, in which situation, on what, with a concrete example)

<details><summary>Background and approach</summary>

(a few lines on the mechanism the reader needs to know first)

### What was happening

- Example: (a concrete situation with numbers)
- The causes are (one or two items)

### How it was fixed

<table width="100%">
<tr><th width="50%">As-is (before)</th><th width="50%">To-be (after)</th></tr>
<tr>
<td width="50%" valign="top">

```mermaid
sequenceDiagram
  participant U as User
  participant A as App
  U->>A: (action)
  A-->>U: (what happened before)
```

</td>
<td width="50%" valign="top">

```mermaid
sequenceDiagram
  participant U as User
  participant A as App
  U->>A: (action)
  A-->>U: (what happens after)
```

</td>
</tr>
</table>

- (design choices, as bullets under the diagrams)

</details>

<details><summary>What changes and what stays the same</summary>

- What changes
  - (differences a user or caller can see)
- What stays the same
  - (people, situations and data that are not affected)

</details>

## What to look at in review

1. (a question you want the reviewer to judge, up to three; if none, drop the number and write "There is nothing in particular." with the reason)
   - (the facts in one or two sentences)
   - I think (your view), because (reason).

## How it was checked

(the result first, in one or two sentences. Then, as bullets for each acceptance criterion, what you did and what you saw. Say what you did not check and what you assumed)

## Findings left open

- (each finding left open from the brief: what remains and why it is not fixed now, in plain words; if none, write "No findings are left open." instead of a bullet)
