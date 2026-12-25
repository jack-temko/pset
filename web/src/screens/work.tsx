import { useEffect, useMemo, useState } from 'react';

import type { Find, Question } from '@/api/gen/work';
import { removedText } from '@/data/course';
import { useNow } from '@/data/now';
import { readPlaces } from '@/data/places';
import {
  findsOf,
  incidentsList,
  questionsOf,
  readingsOf,
  setDef,
  useList,
  useThing,
} from '@/data/resources';
import { act, actFromForm } from '@/data/said';
import { sayDid } from '@/data/undo';
import { workSet } from '@/data/work';
import { ErrorNotice } from '@/units/error-notice';
import { pdfOf, printedOf, type Book } from '@/units/material/types';
import type { ProblemCan } from '@/units/problem';
import { Work } from '@/units/work';
import type { Memory } from '@/units/work/memory';

/** What a problem's menus offer. */
const CAN: ProblemCan = [
  'box',
  'point-out',
  'edit',
  'wrong-problem',
  'paste',
  'notes',
  'move-up',
  'move-down',
  'remove',
  'retry',
];

/** An assignment's tab on the new backend: its problems as they are found,
 *  and everything the student does to them as an action. */
export function WorkTab({
  id,
  memory,
  pageText,
  book,
  onOpenFind,
  onBox,
  onProblem,
  onBackToCourse,
  onRemoved,
}: {
  id: string;
  memory: Memory;
  /** A page of a material as its book numbers it. */
  pageText: (materialId: string, pdf: number) => string;
  /** The course's first textbook, where a page the student names is. */
  book: Book | undefined;
  /** The page link: show the page with this find's box. */
  onOpenFind: (find: Find) => void;
  /** Box a problem on the page, or (none) a new one of this set. */
  onBox: (question: Question | undefined, find: Find | undefined) => void;
  onProblem: (problemId: string | undefined) => void;
  onBackToCourse: () => void;
  /** The assignment was removed from here. */
  onRemoved: () => void;
}) {
  const now = useNow();
  const it = useThing(setDef, id);
  const questions = useList(questionsOf(id));
  const finds = useList(findsOf(id));
  const readings = useList(readingsOf(id));
  const incidents = useList(incidentsList);
  // The pane opens on the problem the student left, so that is read first.
  const [placed, setPlaced] = useState(false);
  useEffect(() => {
    let here = true;
    void readPlaces([{ kind: 'set', id }]).then(() => {
      if (here) setPlaced(true);
    });
    return () => {
      here = false;
    };
  }, [id]);

  const why = useMemo(
    () => (incidents.state === 'ready' ? incidents.items : []),
    [incidents],
  );
  const failed = [it, questions, finds, readings]
    .flatMap((s) => (s.state === 'failed' ? [s.error] : []))
    .at(0);
  if (failed !== undefined || it.state === 'gone') {
    return (
      <div className="p-6">
        <ErrorNotice
          error={
            failed ?? {
              what: 'This assignment isn’t there any more.',
              why: 'It was removed.',
            }
          }
        />
      </div>
    );
  }
  if (
    !placed ||
    it.state !== 'ready' ||
    questions.state !== 'ready' ||
    finds.state !== 'ready' ||
    readings.state !== 'ready'
  ) {
    return (
      <div className="px-6">
        <Work loading />
      </div>
    );
  }
  const set = workSet(
    it.value,
    questions.items,
    finds.items,
    readings.items,
    why,
    pageText,
    (pdf) => String((book && printedOf(book, pdf)) ?? pdf),
  );
  const labelOf = (q: string) =>
    set.problems.find((p) => p.id === q)?.label ?? 'the problem';
  return (
    <div className="px-6">
      <Work
        key={id}
        set={set}
        memory={memory}
        today={now}
        can={CAN}
        onOpenPage={(_page, q) => {
          const find = finds.items.find((f) => f.questionId === q);
          if (find) onOpenFind(find);
        }}
        onBox={(q) => {
          onBox(
            questions.items.find((x) => x.id === q),
            finds.items.find((f) => f.questionId === q),
          );
        }}
        onProblem={onProblem}
        onBackToCourse={onBackToCourse}
        onMark={(q, done) => void act('question.done', { id: q, done })}
        onRemove={(q) =>
          void act('question.remove', { id: q }, `Removed ${labelOf(q)}.`)
        }
        onMove={(q, by) => {
          const at = set.problems.findIndex((p) => p.id === q);
          const position = at + by;
          if (position < 0 || position >= set.problems.length) return;
          void act('question.move', { id: q, position });
        }}
        onEditProblem={(q, next) => {
          const page = next.page === undefined ? 0 : Number(next.page);
          return actFromForm('question.edit', {
            id: q,
            text: next.text,
            find: next.find,
            // Pages travel as PDF pages; the student reads the printed one.
            pinPage: page > 0 && book ? pdfOf(book, page) : page,
          });
        }}
        onNote={(q, notes) =>
          actFromForm('question.notes', { id: q, notes: [...notes] })
        }
        onFix={(fix, q) => {
          const step = questions.items
            .find((x) => x.id === q)
            ?.steps.find((s) => s.state === 'failed');
          if (fix === 'retry' && step?.incidentId !== undefined) {
            void act('incident.try_again', { id: step.incidentId });
          }
        }}
        onAdd={(drafts) =>
          actFromForm('question.add', { setId: id, drafts: [...drafts] })
        }
        onEdit={async (next) => {
          const renamed =
            next.name === set.name
              ? undefined
              : await actFromForm('set.rename', { id, title: next.name });
          if (renamed !== undefined || next.due === it.value.due) {
            return renamed;
          }
          return actFromForm('set.due', { id, due: next.due });
        }}
        onTurnIn={(turnedIn) => void act('set.turn_in', { id, turnedIn })}
        onDelete={() => {
          void act('set.remove', { id }).then((done) => {
            if (done === undefined) return;
            sayDid(removedText(set.name, done), done);
            onRemoved();
          });
        }}
        onPrint={() => {
          window.open(`/api/sets/${id}/worksheet`, '_blank', 'noopener');
        }}
      />
    </div>
  );
}
