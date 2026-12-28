import { errorMessage } from "@cairn-go/client";
import { Button, ErrorAlert, Input } from "@cairn-go/ui";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { getOrdersGetListQueryKey, useOrdersCreate, useOrdersGetList } from "../api/orders.ts";

export function OrdersPage() {
  const queryClient = useQueryClient();
  const [reference, setReference] = useState("");
  const orders = useOrdersGetList();
  const create = useOrdersCreate({
    mutation: {
      onSuccess: () => {
        setReference("");
        return queryClient.invalidateQueries({ queryKey: getOrdersGetListQueryKey() });
      },
    },
  });
  const error = orders.error ?? create.error;

  return (
    <section className="flex max-w-md flex-col gap-4">
      <h1 id="orders">Orders</h1>
      <form
        className="flex gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          create.mutate({ data: { reference } });
        }}
      >
        <Input
          aria-label="Reference"
          value={reference}
          onChange={(event) => {
            setReference(event.target.value);
          }}
        />
        <Button type="submit">Place</Button>
      </form>
      {error && <ErrorAlert>{errorMessage(error)}</ErrorAlert>}
      <ul aria-labelledby="orders">
        {orders.data?.items.map((order) => (
          <li key={order.reference}>{order.reference}</li>
        ))}
      </ul>
    </section>
  );
}
