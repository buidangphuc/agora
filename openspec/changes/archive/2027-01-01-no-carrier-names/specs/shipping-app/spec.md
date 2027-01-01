## ADDED Requirements

### Requirement: No real carrier is named

No tracked file SHALL name a real carrier, outside the plans, the archived changes, the lock files, binary files and the refusing test itself. A name SHALL count when no letter stands directly before or after it, and its capitals SHALL count, so that the ordinary Vietnamese words for fast delivery in a sentence pass. The refusal SHALL name the file and the line.

#### Scenario: Shipping app: A real carrier name is refused
- **WHEN** a tracked file holds the name of a real carrier, also beside a digit or an underscore
- **THEN** the check fails and names the file and the line
- **VERIFIED BY**: `tools/asdlc/tests/test_no_carrier_names.py` `test_no_tracked_file_names_a_real_carrier`, `test_each_name_is_found_with_its_line`, `test_a_name_beside_a_digit_or_a_sign_is_found`

#### Scenario: Shipping app: Ordinary words pass
- **WHEN** a sentence speaks of fast delivery in ordinary words
- **THEN** the check passes
- **VERIFIED BY**: `tools/asdlc/tests/test_no_carrier_names.py` `test_ordinary_words_pass`
