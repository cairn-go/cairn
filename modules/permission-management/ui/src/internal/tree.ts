import { matches } from "@cairn-go/ui";
import type {
  PermissionManagementPermissionGrantInfoDto,
  PermissionManagementPermissionGroupDto,
} from "./api/model/index.ts";

type Permission = PermissionManagementPermissionGrantInfoDto;

/** The parents of a permission, up to the top of its group. */
function ancestorsOf(name: string, permissions: Permission[]): Permission[] {
  const parentName = permissions.find((permission) => permission.name === name)?.parentName;
  const parent = permissions.find((permission) => permission.name === parentName);
  return parent ? [parent, ...ancestorsOf(parent.name, permissions)] : [];
}

function descendantsOf(name: string, permissions: Permission[]): Permission[] {
  return permissions
    .filter(({ parentName }) => parentName === name)
    .flatMap((child) => [child, ...descendantsOf(child.name, permissions)]);
}

/** What else changes with a permission: its missing ancestors, or its granted descendants. */
function changedWith(name: string, granted: string[], permissions: Permission[]): Permission[] {
  return granted.includes(name)
    ? descendantsOf(name, permissions).filter((other) => granted.includes(other.name))
    : ancestorsOf(name, permissions).filter((other) => !granted.includes(other.name));
}

/** Grants a permission with its ancestors, or revokes it with its descendants, as the API does. */
export function toggle(name: string, granted: string[], permissions: Permission[]): string[] {
  const changed = [name, ...changedWith(name, granted, permissions).map((other) => other.name)];
  return granted.includes(name)
    ? granted.filter((other) => !changed.includes(other))
    : [...granted, ...changed];
}

/** Whether the caller may change a permission, and all that changes with it. */
export function isChangeable(
  permission: Permission,
  granted: string[],
  permissions: Permission[],
): boolean {
  return [permission, ...changedWith(permission.name, granted, permissions)].every(
    ({ isEditable }) => isEditable,
  );
}

/** What "Select all" shows of the permissions it is about, and what it makes of them. */
export interface Selection {
  isGranted: boolean | "indeterminate";
  /** The names granted once it is used: undefined when the caller may change none of them. */
  next: string[] | undefined;
}

/**
 * Grants all these permissions, with their ancestors, or, when no more can be, revokes them,
 * with their descendants. Those that the caller may not change, alone or with what changes
 * with them, stay as they are.
 */
export function selectAll(
  targets: Permission[],
  granted: string[],
  permissions: Permission[],
): Selection {
  const count = countGranted(granted, targets);
  const changeable = targets.filter((permission) => isChangeable(permission, granted, permissions));
  const grantable = changeable.filter(({ name }) => !granted.includes(name));
  const isGranting = grantable.length > 0;
  return {
    isGranted: count > 0 && (count === targets.length || "indeterminate"),
    next:
      changeable.length === 0
        ? undefined
        : (isGranting ? grantable : changeable).reduce(
            // One of them may have changed already with another.
            (names, { name }) =>
              names.includes(name) === isGranting ? names : toggle(name, names, permissions),
            granted,
          ),
  };
}

/** What a search finds in a group. */
interface FoundGroup {
  group: PermissionManagementPermissionGroupDto;
  /** The permissions that match: all of them when the group's own name does. */
  found: Permission[];
  /** The same with their ancestors, which only say where they are. */
  shown: Permission[];
}

/**
 * The permissions that a search finds by their label, their technical name or their
 * group. A group without any is left out.
 */
export function search(
  groups: PermissionManagementPermissionGroupDto[],
  text: string,
): FoundGroup[] {
  const isFound = (name: string) => matches(labelOf(name), text) || matches(name, text);
  return groups
    .map((group) => {
      const { name, permissions } = group;
      const found = isFound(name)
        ? permissions
        : permissions.filter((permission) => isFound(permission.name));
      const names = new Set(
        found.flatMap((permission) => [permission, ...ancestorsOf(permission.name, permissions)]),
      );
      return { group, found, shown: permissions.filter((permission) => names.has(permission)) };
    })
    .filter(({ found }) => found.length > 0);
}

/** How many of these permissions are granted. */
export function countGranted(granted: string[], permissions: Permission[]): number {
  return permissions.filter(({ name }) => granted.includes(name)).length;
}

/** Whether some of a permission and its descendants are granted, but not all: a descendant at least. */
export function isPartial(name: string, granted: string[], permissions: Permission[]): boolean {
  const descendants = descendantsOf(name, permissions);
  const count = countGranted(granted, descendants);
  return count > 0 && (count < descendants.length || !granted.includes(name));
}

/** The words of a name's last part: "Manage roles" for "Identity.Users.ManageRoles". */
export function labelOf(name: string): string {
  const words = name
    .slice(name.lastIndexOf(".") + 1)
    .replace(/(?<=[a-z])(?=[A-Z])/g, " ")
    .toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}
