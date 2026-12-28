import { AccordionContent, AccordionItem, AccordionTrigger, Badge } from "@cairn-go/ui";
import type {
  PermissionManagementPermissionGrantInfoDto,
  PermissionManagementPermissionGroupDto,
} from "../api/model/index.ts";
import { countGranted, labelOf, selectAll } from "../tree.ts";
import { PermissionTree } from "./permission-tree.tsx";
import { SelectAll } from "./select-all.tsx";

interface PermissionGroupProps {
  group: PermissionManagementPermissionGroupDto;
  /** Those of its permissions that the search finds. */
  found: PermissionManagementPermissionGrantInfoDto[];
  /** The same with their ancestors. */
  shown: PermissionManagementPermissionGrantInfoDto[];
  /** The names of the permissions granted, of every group. */
  granted: string[];
  onChange: (granted: string[]) => void;
}

/** The permissions that a module defines, in a section that opens and closes. */
export function PermissionGroup({ group, found, shown, granted, onChange }: PermissionGroupProps) {
  const { name, permissions } = group;

  return (
    <AccordionItem value={name}>
      <AccordionTrigger className="hover:no-underline">
        <span className="flex min-w-0 flex-1 items-center justify-between gap-3">
          <span className="flex min-w-0 flex-col">
            <span className="truncate">{labelOf(name)}</span>{" "}
            <span className="truncate text-xs font-normal text-muted-foreground">{name}</span>
          </span>{" "}
          <Badge variant="secondary">
            {`${String(countGranted(granted, permissions))} / ${String(permissions.length)}`}{" "}
            <span className="sr-only">granted</span>
          </Badge>
        </span>
      </AccordionTrigger>
      <AccordionContent className="flex flex-col gap-3">
        <div className="border-b px-2 pb-3">
          <SelectAll
            id={`${name}-all`}
            label={`Select all in ${labelOf(name)}`}
            selection={selectAll(found, granted, permissions)}
            onChange={onChange}
          />
        </div>
        <PermissionTree
          permissions={permissions}
          shown={shown}
          granted={granted}
          onChange={onChange}
        />
      </AccordionContent>
    </AccordionItem>
  );
}
