class DiscountRules
  def self.percent_off(subtotal_cents:, loyalty_years:)
    base = subtotal_cents >= 10_000 ? 10 : 0
    [base + (loyalty_years * 2), 25].min
  end
end
