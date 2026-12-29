// The catalog encodes a space-separated set. FR-01 and NFR-01 are distinct.
export const hasBasis = (refs: string, id: string) => refs.split(/\s+/).includes(id);
