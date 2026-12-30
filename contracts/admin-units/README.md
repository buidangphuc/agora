# Administrative units of Vietnam

| File | Content |
|---|---|
| `units.json` | the 34 provinces and 3,321 wards of today with their official codes, as of 2026-09-20 |
| `legacy.json` | the 63 provinces, 696 districts and 10,040 wards before 2025-07-01; `to` lists the codes of the wards of today, the most likely one first. 471 old wards have 2 to 5. An empty ward name stands for an island district without wards |

Each province in `units.json` has a `region`, `north`, `central` or `south`, from the table in `tools/admin_units/build.py`.

`tools/admin_units/build.py` writes both files; do not edit them by hand. `tools/asdlc/tests/test_admin_units.py` checks them.

Sources, both MIT (licence files beside this one):

| Source | Version | Files | Used for |
|---|---|---|---|
| github.com/ThangLeQuoc/vietnamese-provinces-database | v5.2.0, commit 62b1abdf | `json/vn_only_simplified_json_generated_data_vn_units_minified.json` | codes, names and types of today |
| github.com/tranngocminhhieu/vietnamadminunits | commit 7fac8c45 | `converter_2025.json`, `parser_from_2025.json`, `parser_legacy.json` in `vietnamadminunits/data` | old units and their successors |

To update: download the new files, then

```bash
python3 tools/admin_units/build.py --codes <units.json> --mapping <directory of the three files> --out contracts/admin-units
```

A code stays the same when a unit changes its type or name. The data is community work: the counts and the links are tested, single wards are not
compared with the official list.
