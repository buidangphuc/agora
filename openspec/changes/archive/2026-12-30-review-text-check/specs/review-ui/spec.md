## ADDED Requirements

### Requirement: The review dialog says what is refused and that a review is final
The review dialog SHALL say before sending that a review cannot be changed later. When the review is refused for its text, the dialog SHALL stay open with the text "Đánh giá không được chứa số điện thoại, đường link, email hoặc từ ngữ thô tục." and SHALL keep what was typed.

#### Scenario: The dialog says that a review is final
- **WHEN** a buyer opens the review dialog
- **THEN** it shows "Sau khi gửi, bạn không thể sửa đánh giá."
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `says before sending that a review cannot be changed`

#### Scenario: A refused text is explained
- **WHEN** the gateway answers `InvalidArgument` with the reason `REVIEW_TEXT_REFUSED`, or `InvalidArgument` without a reason
- **THEN** the action answers with the text about contact details, or with the hint to the orders page as before
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `explains a refused review text`
