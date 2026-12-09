class InventorySync
  def self.call(stock, deltas)
    deltas.each_with_object(stock.dup) do |(sku, delta), result|
      result[sku] = [result.fetch(sku, 0) + delta, 0].max
    end
  end
end
