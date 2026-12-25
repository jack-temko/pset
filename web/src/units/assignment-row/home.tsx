import { Plus } from 'lucide-react';
import { useState } from 'react';

import { useCommands } from '@/lib/commands';
import { KEYS } from '@/lib/shortcuts';
import { Button } from '@/units/button';
import { CourseRow } from '@/units/course-row';
import { List, LIST_CAP } from '@/units/list';
import { countBeside } from '@/units/list/count';
import { NewRow } from '@/units/list-row/new-row';
import { SectionHeading } from '@/units/section-heading';
import { AssignmentRow } from './index';
import { listAssignments } from './listed';
import type { CourseSummary, HomeSet } from './lists';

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
  useCommands([
    {
      id: 'course.add',
      name: 'Add course',
      key: KEYS.home['course.add'],
      run: () => {
        setAdding(true);
      },
    },
  ]);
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
              <NewRow
                key="new"
                label="Course name"
                placeholder="Course name, such as ECE 210"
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
