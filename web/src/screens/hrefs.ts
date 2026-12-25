/** Where each screen lives (the screens grill's table). Every link on a
 *  screen is made here, so a route is written once. */
export const HOME = '/';
export const SETTINGS = '/settings';

const q = encodeURIComponent;

export const courseHref = (id: string) => `/courses/${q(id)}`;

/** The workspace, opened on a set or a material. It turns this into its own
 *  address (every tab and page) as soon as it is in. */
export const setHref = (courseId: string, setId: string) =>
  `${courseHref(courseId)}/work?set=${q(setId)}`;
export const materialHref = (
  courseId: string,
  materialId: string,
  page?: number,
) =>
  `${courseHref(courseId)}/work?material=${q(materialId)}${
    page === undefined ? '' : `&page=${String(page)}`
  }`;

/** The list pages a "Show all" opens, already filtered to its list. */
export const COURSES = '/courses';
export const ASSIGNMENTS = '/assignments';
export const MATERIALS = '/materials';
export const MEMORIES = '/memories';
export const filtered = (
  page: string,
  by: { course?: string; state?: string },
) => {
  const p = new URLSearchParams();
  if (by.course !== undefined) p.set('course', by.course);
  if (by.state !== undefined) p.set('state', by.state);
  const s = p.toString();
  return s === '' ? page : `${page}?${s}`;
};
