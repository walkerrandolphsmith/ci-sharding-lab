RSpec.describe InvoiceCalculator do
  it "adds tax to the subtotal" do
    lines = [{ unit_cents: 1_000, quantity: 2 }, { unit_cents: 500, quantity: 1 }]
    expect(described_class.total_cents(lines, tax_rate: 0.1)).to eq(2_750)
  end
end
