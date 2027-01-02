## Decisions

1. **The open row is deleted, not closed.** A closed debt is never opened again, so that late messages do no harm. A correction to no cash can itself be corrected later; then the debt has to open again. A debt that ended with `CASH_DONE` or `CASH_CLOSED` stays closed.
2. **Only a booked correction ends it.** A body that `payment` refuses again proves nothing about the cash, so the hold stays. An undo that is booked never changes its parts.
3. **The ledger gets no batch.** The debt never had one. The balance stays and only the held part falls.
4. **The sentence about a release never speaks of the whole wallet.** A cash debt is held from any order, and the event of a release cannot know it at the time of reading. The text names the hold of the order and sends the seller to the wallet, which has "chờ bạn trả tiền mặt theo phán quyết". It does not promise a withdrawal.
5. **Button and sentence share one rule.** `claimedWithoutGoods` in the web contract decides the sentence of the card and the name of the button, so they cannot contradict each other. `order` still decides whether anything is offered.
