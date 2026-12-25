import { Plus } from 'lucide-react';
import { useState } from 'react';

import { Button } from '@/units/button';
import { CourseRow } from '@/units/course-row';
import { List, LIST_CAP } from '@/units/list';
import { countBeside } from '@/units/list/count';
import { ListRow } from '@/units/list-row';
import { SectionHeading } from '@/units/section-heading';
import { TextField } from '@/units/text-field';
import { AssignmentRow } from './index';
import { listAssignments } from './listed';
import type { CourseSummary, HomeSet } from './lists';

/** The new course's name, typed where its row will be: Enter adds it, Escape
 *  or an empty name puts the row away (home-d21). */
function NewCourse({
  onAdd,
  onClose,
}: {
  onAdd: (name: string) => void;
  onClose: () => void;
}) {
  const [name, setName] = useState('');
  return (
    <ListRow
      title=""
      wrap
      titleField={
        <TextField
          label="Course name"
          placeholder="Course name, such as ECE 210"
          value={name}
          onChange={setName}
          onCommit={(v) => {
            const typed = v.trim();
            onClose();
            if (typed !== '') onAdd(typed);
          }}
          onCancel={onClose}
          inline="row"
          autoFocus
        />
      }
      meta={['Enter adds it']}
    />
  );
}

/** Home's two lists: Assignments, then Courses, 40 apart. */
export function HomeLists({
  workHref,
  coursesHref,
  today,
  sets,
  courses,
  onAddCourse,
}: {
  /** Where Assignments' "Show all" goes. */
  workHref: string;
  /** Where Courses' "Show all" goes. */
  coursesHref: string;
  /** The moment "due soon" and "opened 2 h ago" count from. */
  today: Date;
  sets: readonly HomeSet[];
  courses: readonly CourseSummary[];
  /** Adds a course by name. */
  onAddCourse?: (name: string) => void;
}) {
  const [adding, setAdding] = useState(false);
  const all = listAssignments(sets, today);
  return (
    <div className="space-y-10">
      <div>
        <SectionHeading count={countBeside(all.length)}>
          Assignments
        </SectionHeading>
        <div className="mt-3">
          <List
            cap={LIST_CAP}
            showAllHref={workHref}
            empty={
              courses.length === 0
                ? 'Your assignments show here, the next one due first'
                : 'Nothing due in the next 7 days'
            }
          >
            {all.map((a) => (
              <AssignmentRow
                key={a.id ?? a.set}
                {...a}
                href={a.href ?? '#'}
                courseHref={a.courseHref ?? '#'}
                today={today}
              />
            ))}
          </List>
        </div>
      </div>
      <div>
        <SectionHeading
          count={countBeside(courses.length)}
          button={
            <Button
              icon={Plus}
              onPress={() => {
                setAdding(true);
              }}
            >
              Add course
            </Button>
          }
        >
          Courses
        </SectionHeading>
        <div className="mt-3">
          <List
            // The row being typed is beside the five, not one of them.
            cap={adding ? LIST_CAP + 1 : LIST_CAP}
            showAllHref={coursesHref}
            empty="No courses yet. Add one to start."
          >
            {adding && (
              <NewCourse
                key="new"
                onAdd={(name) => {
                  onAddCourse?.(name);
                }}
                onClose={() => {
                  setAdding(false);
                }}
              />
            )}
            {courses.map((c) => (
              <CourseRow key={c.id ?? c.name} {...c} href={c.href ?? '#'} />
            ))}
          </List>
        </div>
      </div>
    </div>
  );
}
