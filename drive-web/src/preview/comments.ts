// The comments on the file previewed, as the drive keeps them beside it:
// read anew after each change, by whomever (files/ofFile.ts), and once more
// each half minute while the preview stays open: one read with no sign-in
// is told of none.
import { useCallback, useEffect } from "react";
import { useOfFile } from "../files/ofFile";
import { readAnchor, type Picked, type Region } from "@leafen/shared-web/commentParts";
import { previewApi, type DriveComment } from "./previewApi";

const AGAIN = 30_000;
const NONE: DriveComment[] = [];

/** Which comments are shown: none, those open, or the resolved too. */
export type CommentsShown = "hidden" | "open" | "all";

/** `version`: the one its part was picked in; `kept`: come back to with its file, not just begun: the keyboard stays with the preview. */
export type Draft = Picked & { kept?: boolean };

export function useComments(fileId: string | undefined, fail: (error: unknown) => void) {
  const { now, again } = useOfFile(fileId, previewApi.comments, NONE);
  useEffect(() => {
    const timer = window.setInterval(() => document.visibilityState === "visible" && void again(), AGAIN);
    return () => window.clearInterval(timer);
  }, [again]);
  /** Does something to the comments, then reads them; whether it was done. */
  const change = useCallback(
    async (work: () => Promise<unknown>): Promise<boolean> => {
      try {
        await work();
        await again();
        return true;
      } catch (error) {
        fail(error);
        return false;
      }
    },
    [again, fail],
  );
  return { comments: now ?? NONE, change };
}

export const regionsOfComment = (comment: DriveComment): Region[] => readAnchor(comment.anchor);

/** The moment of a film a comment is about, where it has one. */
export const timeOf = (regions: Region[]): number | undefined => regions.find((region) => region.time !== undefined)?.time;

/** The addresses a comment names with @, as the server reads them. */
export function namedIn(text: string): string[] {
  const found = [...text.matchAll(/(?:^|[\s(,;])[@+]([^\s@<>(),;]+@[^\s@<>(),;]+\.[^\s@<>(),;.!?:]+)/g)].map((match) => match[1]);
  return [...new Set(found)];
}
