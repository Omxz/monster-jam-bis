# Formats

## The BiS string

```
MJBIS1;<class>;<spec>;<slot>:<item id>:<enchant id>:<random suffix id>;...
```

Example:

```
MJBIS1;Warlock;Affliction;1:16929:2588:0;2:18814:0:0;11:19147:0:1200;16:17103:2504:0
```

- `class` and `spec` are the names WoWSims shows (`Warlock`, `Affliction`). A list is stored per
  character and spec, so one character can have a list for each spec.
- Slots are the game's inventory slot ids:

  | id | slot | id | slot | id | slot |
  | --- | --- | --- | --- | --- | --- |
  | 1 | Head | 7 | Legs | 13 | Trinket 1 |
  | 2 | Neck | 8 | Feet | 14 | Trinket 2 |
  | 3 | Shoulder | 9 | Wrist | 15 | Back |
  | 5 | Chest | 10 | Hands | 16 | Main Hand |
  | 6 | Waist | 11 | Finger 1 | 17 | Off Hand |
  | | | 12 | Finger 2 | 18 | Ranged |

- The enchant id is the enchant's effect id (the number an item link carries), 0 for none. The suffix is
  the "of the ..." random suffix id, 0 for none. Both may be left out: `1:16929` is fine.
- Empty slots are left out.

To write one by hand from any gear list, look the item ids up on Wowhead (the number in the item's URL).

## The wire format (addon to addon)

Prefix `MJBIS`, guild channel (requests go by whisper). Each message:

```
<message id>\t<part>\t<parts>\t<data>
```

Parts are joined in order into a payload, whose first letter is its kind:

| Kind | Body | Meaning |
| --- | --- | --- |
| `V` | `<key>=<ts>,<key>=<ts>,...` | The lists I hold. Key is `<Name-Realm>#<spec>`, ts is server time. |
| `P` | `E1;<owner>;<ts>;<deleted 0/1>;<label>;<BiS string>` | One list. |
| `R` | `<key>,<key>,...` | Please send me these. |
