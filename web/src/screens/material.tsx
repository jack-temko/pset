import { useEffect, useState } from 'react';

import { get, viewOf } from '@/api/client';
import type {
  Contents,
  ContentsEntry,
  Material as Mat,
} from '@/api/gen/material';
import {
  incidentsList,
  materialDef,
  useList,
  useThing,
} from '@/data/resources';
import { act } from '@/data/said';
import { bookOf, pageImage } from '@/data/workspace';
import { Material, type MaterialProps } from '@/units/material';

const NONE: readonly ContentsEntry[] = [];

/** A material's contents, read again when a new version or the contents step
 *  gives it others. One that can't be read has none, and the pane then has
 *  no Contents button. */
function useContents(mat: Mat | undefined): readonly ContentsEntry[] {
  const step = mat?.steps.find((s) => s.name === 'contents');
  const id = mat?.id;
  const key = `${mat?.versionId ?? ''}:${step?.state ?? ''}`;
  const [held, setHeld] = useState(NONE);
  useEffect(() => {
    if (id === undefined) return;
    let here = true;
    get<Contents>(`/api/materials/${id}/contents`).then(
      (c) => {
        if (here) setHeld(c.entries);
      },
      () => {
        if (here) setHeld(NONE);
      },
    );
    return () => {
      here = false;
    };
  }, [id, key]);
  return held;
}

/** The material pane on the new backend. Its pages can be read as soon as
 *  PSet knows how many there are, long before they are all read in. */
export function MaterialTab({
  id,
  ...pane
}: { id: string } & Pick<
  MaterialProps,
  | 'tabId'
  | 'memory'
  | 'page'
  | 'flash'
  | 'boxing'
  | 'startBoxes'
  | 'onBoxes'
  | 'onPage'
  | 'onDone'
  | 'onCancel'
>) {
  const it = useThing(materialDef, id);
  const incidents = useList(incidentsList);
  const mat = it.state === 'ready' ? it.value : undefined;
  const contents = useContents(mat);
  if (it.state === 'loading') {
    return <Material loading name="" {...pane} />;
  }
  if (mat === undefined) {
    return (
      <Material
        name=""
        book={{ pdfPages: 1, runs: [], aspect: 1, contents: [] }}
        {...pane}
        status="failed"
        failure={
          it.state === 'failed'
            ? it.error
            : {
                ...viewOf('request.gone'),
                what: 'This material isn’t there any more.',
                why: 'It was removed.',
                fix: undefined,
              }
        }
      />
    );
  }
  const failed = mat.steps.find((s) => s.state === 'failed');
  const why =
    failed && incidents.state === 'ready'
      ? incidents.items.find((i) => i.id === failed.incidentId)
      : undefined;
  return (
    <Material
      // Another version is another book: its pages start over.
      key={mat.versionId}
      {...pane}
      name={mat.title}
      book={bookOf(mat, contents)}
      image={pageImage(mat.versionId)}
      status={
        mat.pageCount > 0
          ? 'ready'
          : failed === undefined
            ? 'reading'
            : 'failed'
      }
      failure={why?.error}
      onRetry={
        why?.state === 'open'
          ? () => {
              void act('incident.try_again', { id: why.id });
            }
          : undefined
      }
    />
  );
}
