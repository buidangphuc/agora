## Context

`identity` owns addresses, `order` copies one into each order. The unit data was built and checked before this change
(`contracts/admin-units/README.md` names sources, versions and the update command).

## Decisions

### D1. The codes of today are the only stored truth

The old units have no codes in the data and would need a second fee rule. The form finds the unit of today from the old one. In the table
471 of 10,040 old wards have 2 to 5 successors: the form then asks and never picks one itself.

### D2. Province is an enum, ward is a string

The 34 provinces change rarely and `order` compares them in code, so they are an enum with the official codes as numbers
(`PROVINCE_HA_NOI = 1`, `PROVINCE_HO_CHI_MINH = 79`). The names of the values have no unit type: Quảng Ninh, Bắc Ninh and Đồng Nai became
cities in 2026 and kept their codes. The 3,321 wards change with every reform, so `ward_code` is the official code of 5 digits, checked
against the data.

The enum has its own file, `contracts/platform/identity/v1/province.proto`.

### D3. One file, two readers

- Go: the package `contracts/admin-units` embeds `units.json`. It answers the name of a province, the name of a ward, and whether a ward
  lies in a province. The shared Go image gets the folder through its allow-list.
- Web: `@fe-platform/contract/admin-units` loads `units.json` and `legacy.json` with a dynamic `import()`, so each file is a chunk of its own.
  29 KB (units) and 77 KB (old units) compressed. Not chosen: one file per province, which adds 97 files and a build step to save about
  28 KB once per form.
- Not chosen: an RPC for the lists. It adds calls to a form for data that changes with a release.

### D4. Names

`identity` fills `province_name` ("Hà Nội") and `ward_name` ("Phường Ba Đình") from the data on every read. `order` copies codes and names
into the order, because a unit can be renamed later. A screen shows the names it got and needs no list.

### D5. Checks

`CreateAddress` and `UpdateAddress`: recipient, phone and street as today, then a known province, then a ward of this province. Each break is
`INVALID_ARGUMENT`. `CreateOrder` refuses an address without a province as it refused one without a city.

### D6. The form

| Data / State | Owner | Type | Lifecycle |
|---|---|---|---|
| province and ward code | `AddressUnitFields` | controlled value | until saved or closed |
| old province, district, ward | `AddressUnitFields` | React state | until the form closes; never sent |
| unit lists | module cache of the dynamic import | constant | page |

- A change of the province clears the ward. A change of any old unit clears the value until the old ward leads to a unit of today.
- One successor is filled in and shown. Several are radio buttons without a preselection.
- Both lists are comboboxes with a text input. The search ignores accents and case. Escape closes the list before it closes the dialog.
- A list that cannot be loaded shows an error with "Thử lại"; the form cannot be sent without a ward.

## Risks

- The unit data is community work. Counts, links and province codes are tested, single wards are not.
- The fee of the whole province 79 is the inner-city fee. The owner may change it later; it is one set of two values.
