class InvoiceCalculator
  def self.total_cents(lines, tax_rate:)
    subtotal = lines.sum { |line| line.fetch(:unit_cents) * line.fetch(:quantity) }
    subtotal + (subtotal * tax_rate).round
  end
end
