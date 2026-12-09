class OrderStateMachine
  TRANSITIONS = {
    "pending" => %w[paid cancelled],
    "paid" => %w[shipped refunded],
    "shipped" => %w[delivered],
  }.freeze

  def self.can_transition?(from, to)
    TRANSITIONS.fetch(from, []).include?(to)
  end
end
