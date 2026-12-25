package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/jackt/pset/internal/cleanup"
)

// client is a running PSet's address.
type client string

type row struct {
	Kind   string   `json:"kind"`
	Text   string   `json:"text"`
	Labels []string `json:"labels"`
	Notes  []string `json:"notes"`
	Unread bool     `json:"unread"`
}

type group struct {
	Due  string `json:"due"`
	Rows []row  `json:"rows"`
}

type assignment struct {
	Groups []group `json:"groups"`
}

// read is an assignment being read, or read and waiting for review.
type read struct {
	ID    string `json:"id"`
	Steps []struct {
		State      string `json:"state"`
		IncidentID string `json:"incidentId"`
		Usage      *struct {
			Total struct {
				Calls int      `json:"calls"`
				Cost  *float64 `json:"cost"`
			} `json:"total"`
		} `json:"usage"`
	} `json:"steps"`
	Assignment *assignment `json:"assignment"`
}

type incident struct {
	ID    string `json:"id"`
	Error struct {
		ID   string `json:"id"`
		What string `json:"what"`
		Why  string `json:"why"`
	} `json:"error"`
}

// step is its one step's state, and the incident it failed or waits on.
func (r read) step() (state, incident string) {
	if len(r.Steps) == 0 {
		return "missing", ""
	}
	return r.Steps[0].State, r.Steps[0].IncidentID
}

// ended says whether the reading is over, or waits on the student (no key),
// which waiting longer won't change.
func (r read) ended() bool {
	state, incident := r.step()
	return state == "done" || state == "failed" || (state == "waiting" && incident != "")
}

// spend is what reading it cost. The sheet's own import, which names it and
// makes it searchable, is not in it.
func (r read) spend() (calls int, cost float64) {
	for _, s := range r.Steps {
		if s.Usage == nil {
			continue
		}
		calls += s.Usage.Total.Calls
		if s.Usage.Total.Cost != nil {
			cost += *s.Usage.Total.Cost
		}
	}
	return calls, cost
}

// books is the course each material is in, by its title.
func (c client) books() (map[string]string, error) {
	var courses struct {
		Courses []struct{ ID string }
	}
	if err := c.call("GET", "/api/courses", nil, &courses); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, course := range courses.Courses {
		var got struct {
			Materials []struct{ Title string }
		}
		if err := c.call("GET", "/api/courses/"+course.ID+"/materials", nil, &got); err != nil {
			return nil, err
		}
		for _, m := range got.Materials {
			out[m.Title] = course.ID
		}
	}
	return out, nil
}

// start uploads a sheet and starts reading it: the read's id, and the
// action Undo takes it back by.
func (c client) start(courseID, name string, pdf []byte) (id, action string, err error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", name)
	if err == nil {
		_, err = fw.Write(pdf)
	}
	if err := errors.Join(err, mw.Close()); err != nil {
		return "", "", err
	}
	var up struct{ ID string }
	if err := c.send("POST", "/api/uploads", mw.FormDataContentType(), &body, &up); err != nil {
		return "", "", err
	}
	var done struct{ ID, Action string }
	err = c.call("POST", "/api/actions/read.start", map[string]string{"courseId": courseID, "uploadId": up.ID}, &done)
	return done.ID, done.Action, err
}

// read is one of a course's reads as it is now.
func (c client) read(courseID, id string) (read, error) {
	var got struct{ Reads []read }
	if err := c.call("GET", "/api/courses/"+courseID+"/reads", nil, &got); err != nil {
		return read{}, err
	}
	for _, r := range got.Reads {
		if r.ID == id {
			return r, nil
		}
	}
	return read{}, errors.New("the read is gone: something else added or dismissed it")
}

func (c client) incident(id string) (incident, error) {
	var got struct{ Incident incident }
	err := c.call("GET", "/api/incidents/"+id, nil, &got)
	return got.Incident, err
}

// call sends in as JSON, when there is any, and reads the reply into out,
// when it is wanted.
func (c client) call(method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	return c.send(method, path, "application/json", &body, out)
}

func (c client) send(method, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequest(method, string(c)+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer cleanup.Close(resp.Body)
	if resp.StatusCode >= 300 {
		var e struct{ What, Why string }
		cleanup.Log("read the error", json.NewDecoder(resp.Body).Decode(&e))
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, strings.TrimSpace(e.What+" "+e.Why))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
