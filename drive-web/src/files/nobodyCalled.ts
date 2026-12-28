// Whether a search asks for someone by a name nobody here has: it finds
// nothing then for want of the person, and its empty page says so rather than
// that they were given nothing.
import { useEffect, useMemo, useState } from "react";
import { findPeople } from "../people";
import { useDrive } from "../state";
import { namesAsked } from "./searchQuery";

/** The first name a search asks for that is no person's or group's the person finds: "" while there is none, or it isn't known. */
export function useNobodyCalled(search: string): string {
  const { displayName, emailAddress } = useDrive().about.user;
  const [nobody, setNobody] = useState("");
  const asked = useMemo(() => {
    // The person themself isn't among those they find.
    const own = [` ${displayName}`, ` ${emailAddress}`].map((each) => each.toLowerCase());
    return namesAsked(search).filter((name) => !own.some((each) => each.includes(` ${name.toLowerCase()}`)));
  }, [search, displayName, emailAddress]);
  useEffect(() => {
    let live = true;
    setNobody("");
    void Promise.all(asked.map(async (name) => {
      const { people, groups } = await findPeople(name);
      return people.length || groups.length ? "" : name;
    })).then((found) => live && setNobody(found.find(Boolean) ?? ""), () => undefined);
    return () => {
      live = false;
    };
  }, [asked]);
  return nobody;
}
