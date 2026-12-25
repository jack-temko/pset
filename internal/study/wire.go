package study

// Kind is what a stretch of study was.
type Kind string

const (
	// KindReading is reading a material.
	KindReading Kind = "reading"
	// KindHomework is working a set's problems.
	KindHomework Kind = "homework"
	// KindAsking is asking in a course's Ask.
	KindAsking Kind = "asking"
)

// Stretch is a stretch of study as the page sends it, every half-minute and
// once more as it ends: the same id again only moves its end on.
type Stretch struct {
	// ID is the page's own name for the stretch.
	ID string `json:"id"`
	// CourseID is the course it was in.
	CourseID string `json:"courseId"`
	// Kind is what it was.
	Kind Kind `json:"kind"`
	// Started and Ended are RFC 3339 times. An end past the server's clock
	// is clamped to it, and a stretch to six hours.
	Started string `json:"started"`
	Ended   string `json:"ended"`
	// QuestionID is the problem a homework stretch was on, if one was open.
	QuestionID string `json:"questionId,omitempty"`
}

// CourseMinutes is a course's minutes in the week.
type CourseMinutes struct {
	CourseID string `json:"courseId"`
	Minutes  int    `json:"minutes"`
}

// Week is the time spent since the start of the student's week, in minutes:
// by kind, and by course, the most first. Stretches that overlap count once,
// so the parts can differ by a minute from the whole.
type Week struct {
	Homework int `json:"homework"`
	Reading  int `json:"reading"`
	Asking   int `json:"asking"`
	// Total is all the time, every kind's stretches together, an overlap
	// once (reading in one tab while asking in another): never the parts
	// added up.
	Total int `json:"total"`
	// ByCourse never holds a course with no minutes. Never null.
	ByCourse []CourseMinutes `json:"byCourse"`
}

// Day is one study day: it ends at four in the morning, so work past
// midnight counts for the evening it belongs to.
type Day struct {
	// Date is the date it began on (YYYY-MM-DD).
	Date string `json:"date"`
	// ByCourse is the minutes spent, the most first. Never null.
	ByCourse []CourseMinutes `json:"byCourse"`
	// Done is how many problems were marked done that day and still are.
	Done int `json:"done"`
	// Left is how many problems were not done as the day ended (or now, for
	// today), in assignments due on it or in the seven days after: one that
	// was overdue by then is not counted. It is worked out
	// from the assignments as they are now: one whose due date moved counts
	// by its new date, and what was removed since is not counted.
	Left int `json:"left"`
}

// Days is study by day, for the heatmap and the small charts: oldest first,
// only the days with something in them. Never null.
type Days struct {
	Days []Day `json:"days"`
}
