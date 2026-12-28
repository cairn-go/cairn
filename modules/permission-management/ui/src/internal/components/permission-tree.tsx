import { Badge, Checkbox } from "@cairn-go/ui";
import { UserCheck } from "lucide-react";
import type { PermissionManagementPermissionGrantInfoDto } from "../api/model/index.ts";
import { isChangeable, isPartial, labelOf, toggle } from "../tree.ts";

interface PermissionTreeProps {
  /** Those of one group. */
  permissions: PermissionManagementPermissionGrantInfoDto[];
  /** Those of them that the search finds, with their ancestors. */
  shown: PermissionManagementPermissionGrantInfoDto[];
  /** The parent of the permissions to show, empty for the top of the group. */
  parentName?: string;
  /** The names of the permissions granted, of every group. */
  granted: string[];
  onChange: (granted: string[]) => void;
}

export function PermissionTree(props: PermissionTreeProps) {
  const { permissions, shown, parentName = "", granted, onChange } = props;
  const children = shown.filter((permission) => permission.parentName === parentName);
  if (children.length === 0) {
    return null;
  }

  return (
    <ul className="flex flex-col gap-1 [&_ul]:mt-1 [&_ul]:ml-4 [&_ul]:border-l [&_ul]:pl-2">
      {children.map((permission) => (
        <li key={permission.name}>
          <PermissionItem
            permission={permission}
            isGranted={granted.includes(permission.name)}
            isPartial={isPartial(permission.name, granted, permissions)}
            disabled={!isChangeable(permission, granted, permissions)}
            onToggle={() => {
              onChange(toggle(permission.name, granted, permissions));
            }}
          />
          <PermissionTree {...props} parentName={permission.name} />
        </li>
      ))}
    </ul>
  );
}

interface PermissionItemProps {
  permission: PermissionManagementPermissionGrantInfoDto;
  isGranted: boolean;
  isPartial: boolean;
  disabled: boolean;
  onToggle: () => void;
}

function PermissionItem({
  permission: { name, grantedByRoles },
  isGranted,
  isPartial,
  disabled,
  onToggle,
}: PermissionItemProps) {
  const isInherited = grantedByRoles.length > 0;
  const details = [
    `${name}-name`,
    ...(isPartial ? [`${name}-partial`] : []),
    ...(isInherited ? [`${name}-roles`] : []),
  ];

  return (
    // The whole line ticks the box, which only the label names.
    <label
      htmlFor={name}
      className="flex min-h-10 items-start gap-3 rounded-md p-2 transition-colors hover:bg-accent/50 has-disabled:cursor-not-allowed"
    >
      <Checkbox
        id={name}
        className="mt-0.5"
        checked={isGranted}
        disabled={disabled}
        onCheckedChange={onToggle}
        aria-labelledby={`${name}-label`}
        aria-describedby={details.join(" ")}
      />
      <span className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="flex flex-wrap items-center gap-2">
          <span id={`${name}-label`} className="font-medium">
            {labelOf(name)}
          </span>
          {isPartial && (
            <Badge id={`${name}-partial`} variant="secondary">
              Partial
            </Badge>
          )}
          {isInherited && (
            <Badge
              id={`${name}-roles`}
              variant="outline"
              className="shrink text-left wrap-anywhere whitespace-normal"
            >
              <UserCheck aria-hidden />
              Inherited from {grantedByRoles.join(", ")}
            </Badge>
          )}
        </span>
        <span id={`${name}-name`} className="text-xs wrap-anywhere text-muted-foreground">
          {name}
        </span>
      </span>
    </label>
  );
}
