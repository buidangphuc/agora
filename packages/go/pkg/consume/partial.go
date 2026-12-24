package consume

import "fmt"

// RecordError names one record of a batch by its index and says why it failed.
type RecordError struct {
	Index int
	Err   error
}

// PartialError is returned by a BatchHandler that handled its batch except for
// the named records. Each of them goes to the dead-letter topic with its own
// error, then the batch is committed; the handler is not called again. An index
// outside the batch dead-letters the whole batch.
type PartialError []RecordError

func (e PartialError) Error() string {
	if len(e) == 0 {
		return "no failed record"
	}
	return fmt.Sprintf("%d records of the batch failed, first: %v", len(e), e[0].Err)
}
