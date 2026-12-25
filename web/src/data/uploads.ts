import { postForm } from '@/api/client';
import type { Upload } from '@/api/gen/material';

/** Stages a PDF for an action that takes one (`material.add`,
 *  `material.version`, `read.start`): the server keeps it a day. Rejects with
 *  the server's reason, such as a file that is no PDF. */
export function stage(file: File): Promise<Upload> {
  const form = new FormData();
  form.append('file', file);
  return postForm<Upload>('/api/uploads', form);
}
