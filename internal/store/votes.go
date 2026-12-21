package store

import (
	"context"
	"errors"
)

var errClosed = errors.New("the app is stopping")

type Vote struct {
	Event, Poll, Option, Seq int64
	Who                      []byte
	Text                     string // a typed answer, instead of an option
	Took                     int64  // milliseconds from the start of a quiz question
}

// Saved is what the database holds after a vote was handled. Option and Seq
// belong to the newest answer, which may not be the one just sent.
type Saved struct {
	Option, Seq int64
	Open        bool
	Text        string
}

type voteJob struct {
	vote  Vote
	reply chan voteReply
}

type voteReply struct {
	saved Saved
	err   error
}

// Vote returns only once the answer is safely on disk.
func (s *Store) Vote(ctx context.Context, v Vote) (Saved, error) {
	job := voteJob{v, make(chan voteReply, 1)}
	select {
	case s.votes <- job:
	case <-s.quit:
		return Saved{}, errClosed
	case <-ctx.Done():
		return Saved{}, ctx.Err()
	}
	select {
	case r := <-job.reply:
		return r.saved, r.err
	case <-ctx.Done():
		return Saved{}, ctx.Err()
	}
}

// saveVotes writes whatever is waiting as one group. A room answering at once
// then costs a few disk writes instead of hundreds, with no added delay.
func (s *Store) saveVotes() {
	defer close(s.done)
	for {
		var jobs []voteJob
		select {
		case j := <-s.votes:
			jobs = append(jobs, j)
		case <-s.quit:
			return
		}
	gather:
		for len(jobs) < 500 {
			select {
			case j := <-s.votes:
				jobs = append(jobs, j)
			default:
				break gather
			}
		}
		saved, err := s.saveGroup(jobs)
		for i, j := range jobs {
			if err != nil {
				j.reply <- voteReply{err: err}
			} else {
				j.reply <- voteReply{saved: saved[i]}
			}
		}
	}
}

func (s *Store) saveGroup(jobs []voteJob) ([]Saved, error) {
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// The WHERE lines accept only a real option of an open poll in this event,
	// or words if the question asks for them. Sending the same answer again
	// does not cost any time.
	put, err := tx.PrepareContext(ctx, `INSERT INTO votes (poll_id, participant, option_id, seq, text, took)
		SELECT p.id, ?1, o.id, ?2, iif(p.kind IN ('typed', 'cloud', 'text'), ?6, ''), ?7 FROM polls p LEFT JOIN options o ON o.poll_id = p.id AND o.id = ?4 AND p.kind NOT IN ('typed', 'cloud', 'text')
		WHERE p.id = ?3 AND p.event_id = ?5 AND p.phase = 'open' AND (o.id IS NOT NULL OR p.kind IN ('typed', 'cloud', 'text') AND ?6 <> '' AND length(?6) <= iif(p.kind = 'text', 200, 60))
		ON CONFLICT DO UPDATE SET option_id = excluded.option_id, seq = excluded.seq, text = excluded.text,
			took = iif(votes.option_id IS excluded.option_id AND votes.text = excluded.text, votes.took, excluded.took)
		WHERE excluded.seq > votes.seq`)
	if err != nil {
		return nil, err
	}
	defer put.Close()
	read, err := tx.PrepareContext(ctx, `SELECT coalesce(max(v.option_id), 0), coalesce(max(v.seq), 0), coalesce(max(p.phase = 'open'), 0), coalesce(max(v.text), '')
		FROM polls p LEFT JOIN votes v ON v.poll_id = p.id AND v.participant = ?1 WHERE p.id = ?2 AND p.event_id = ?3`)
	if err != nil {
		return nil, err
	}
	defer read.Close()
	out := make([]Saved, len(jobs))
	for i, j := range jobs {
		v := j.vote
		if _, err := put.ExecContext(ctx, v.Who, v.Seq, v.Poll, v.Option, v.Event, v.Text, v.Took); err != nil {
			return nil, err
		}
		if err := read.QueryRowContext(ctx, v.Who, v.Poll, v.Event).Scan(&out[i].Option, &out[i].Seq, &out[i].Open, &out[i].Text); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit()
}
